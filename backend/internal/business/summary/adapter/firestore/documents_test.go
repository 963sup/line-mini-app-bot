package firestore

import (
	summaryDomainEntityMessagecollection "github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/messagecollection"
	summaryDomainEntitySummarization "github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/summarization"
)

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	db "cloud.google.com/go/firestore"
)

func TestSummaryDocumentBoundaryCompatibility(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires local Firestore emulator")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client, err := db.NewClient(ctx, "summary-boundary-local-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	now := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	message := summaryDomainEntityMessagecollection.Message{ID: "m", EventID: "event", UserID: "actor", Text: "text", OccurredAt: now, ExpireAt: now.Add(time.Hour), Epoch: 2, EditedAt: 3}
	job := summaryDomainEntitySummarization.Job{ID: "j", GroupID: "g", Kind: "summary", RetryKey: "retry", Status: "pending", Epoch: 2, Revision: 3, Cutoff: now, ExpireAt: now.Add(time.Hour), Sources: []string{"m"}}
	root := client.Collection("boundary").Doc(fmt.Sprint(time.Now().UnixNano())).Collection("docs")
	for _, tc := range []struct {
		name     string
		old, new any
	}{{"message", message, messageDocument(message)}, {"job", job, jobDocument(job)}} {
		left, right := root.Doc(tc.name+"old"), root.Doc(tc.name+"new")
		if _, err := left.Set(ctx, tc.old); err != nil {
			t.Fatal(err)
		}
		if _, err := right.Set(ctx, tc.new); err != nil {
			t.Fatal(err)
		}
		a, err := left.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		b, err := right.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a.Data(), b.Data()) {
			t.Fatal("summary document format changed")
		}
		if _, ok := b.Data()["ID"]; !ok {
			t.Fatal("legacy upper-case ID changed")
		}
		if tc.name == "message" {
			var got summaryDomainEntityMessagecollection.Message
			if err := decodeMessage(a, &got); err != nil || !reflect.DeepEqual(got, message) {
				t.Fatal("legacy message read failed", err)
			}
		} else {
			var got summaryDomainEntitySummarization.Job
			if err := decodeJob(a, &got); err != nil || !reflect.DeepEqual(got, job) {
				t.Fatal("legacy job read failed", err)
			}
		}
	}
}

func TestDuplicateUnsendKeepsSubsequentJobCurrent(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "summary-boundary-local-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	s := Summary{Client: client, ChannelID: "test"}
	group := fmt.Sprint(time.Now().UnixNano())
	if err := s.Unsend(ctx, group, "source"); err != nil {
		t.Fatal(err)
	}
	job, err := s.Command(ctx, group, "new-command", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Unsend(ctx, group, "source"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Current(ctx, job); err != nil || !ok {
		t.Fatalf("new job invalidated by duplicate unsend: %v", err)
	}
}

func TestRecoverPendingJobAfterMissingQueueDispatch(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "summary-recovery-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	s := Summary{Client: client, ChannelID: fmt.Sprint(time.Now().UnixNano())}
	job, err := s.Command(ctx, "group", "event", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	ref := s.group("group").Collection("summaryJobs").Doc(job.ID)
	if _, err := ref.Update(ctx, []db.Update{{Path: "Cutoff", Value: time.Now().Add(-time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	drain := func(ctx context.Context, group, id string) error {
		claimed, ok, err := s.Claim(ctx, group, id)
		if err != nil {
			return err
		}
		if !ok || claimed.RetryKey != job.RetryKey {
			t.Fatal("missing original job and push key")
		}
		calls++
		return s.Done(ctx, claimed)
	}
	for i := 0; i < 3; i++ {
		if err := s.RecoverPending(ctx, drain); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("recovered %d times", calls)
	}
}

func TestSummaryRemainsCurrentAfterUnrelatedWithdrawal(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "summary-revision-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	s := Summary{Client: client, ChannelID: fmt.Sprint(time.Now().UnixNano())}
	now := time.Now().Add(-time.Second)
	for _, id := range []string{"source", "other"} {
		if err := s.Collect(ctx, "group", summaryDomainEntityMessagecollection.Message{ID: id, UserID: "actor", Text: "original", OccurredAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	job, err := s.Command(ctx, "group", "command", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Unsend(ctx, "group", "unrelated"); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Current(ctx, job); err != nil || !current {
		t.Fatalf("unrelated withdrawal cancelled a job before it read any source: %v, %v", current, err)
	}
	job, claimed, err := s.Claim(ctx, job.GroupID, job.ID)
	if err != nil || !claimed {
		t.Fatalf("claim: %v %v", claimed, err)
	}
	job.Result, job.Sources, job.SourceEdits = "result", []string{"source"}, []int64{0}
	if err := s.Edit(ctx, "group", "other", "changed", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveResult(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := s.Unsend(ctx, "group", "other"); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Current(ctx, job); err != nil || !current {
		t.Fatalf("unrelated edit or withdrawal invalidated the selected sources: %v, %v", current, err)
	}
	if err := s.Edit(ctx, "group", "source", "changed", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Current(ctx, job); err != nil || current {
		t.Fatalf("edited source was still publishable: %v, %v", current, err)
	}
	if err := s.Unsend(ctx, "group", "source"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveResult(ctx, job); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Current(ctx, job); err != nil || current {
		t.Fatalf("withdrawn source could be restored by a worker: %v, %v", current, err)
	}

}

func TestSummaryLeaseTakeoverAndExpiryBlockPublication(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "summary-lease-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	s := Summary{Client: client, ChannelID: fmt.Sprint(time.Now().UnixNano())}
	job, err := s.Command(ctx, "group", "command", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	first, claimed, err := s.Claim(ctx, job.GroupID, job.ID)
	if err != nil || !claimed {
		t.Fatalf("first claim: %v, %v", claimed, err)
	}
	if _, claimed, err := s.Claim(ctx, job.GroupID, job.ID); err == nil || claimed {
		t.Fatalf("a second worker took a live lease: %v, %v", claimed, err)
	}

	ref := s.group(job.GroupID).Collection("summaryJobs").Doc(job.ID)
	past := time.Now().Add(-time.Minute)
	if _, err := ref.Update(ctx, []db.Update{{Path: "LeaseUntil", Value: past}}); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Current(ctx, first); err == nil || current {
		t.Fatalf("an expired lease allowed publication: %v, %v", current, err)
	}
	second, claimed, err := s.Claim(ctx, job.GroupID, job.ID)
	if err != nil || !claimed || second.Lease == first.Lease || second.RetryKey != first.RetryKey {
		t.Fatalf("takeover must change lease and keep delivery identity: %v, %v", claimed, err)
	}
	first.Result, first.SourceEdits = "stale result", []int64{}
	if err := s.SaveResult(ctx, first); err == nil {
		t.Fatal("superseded worker saved a result")
	}
	if err := s.Done(ctx, first); err == nil {
		t.Fatal("superseded worker completed the job")
	}
	if current, err := s.Current(ctx, second); err != nil || !current {
		t.Fatalf("superseded worker affected replacement: %v, %v", current, err)
	}
	if _, err := ref.Update(ctx, []db.Update{{Path: "ExpireAt", Value: past}}); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Current(ctx, second); err != nil || current {
		t.Fatalf("expired job reached the publication gate: %v, %v", current, err)
	}
}

func TestCleanupPageFailureIsAtomicAndReplayUsesCurrentSelection(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "summary-cleanup-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	s := Summary{Client: client, ChannelID: fmt.Sprint(time.Now().UnixNano())}
	jobs := s.group("group").Collection("summaryJobs")
	for _, id := range []string{"a", "b", "c"} {
		if _, err := jobs.Doc(id).Set(ctx, map[string]any{"Epoch": 1}); err != nil {
			t.Fatal(err)
		}
	}
	query := jobs.Where("Epoch", "<", 2).Limit(2)
	failure := errors.New("stop after scheduling a deletion")
	count := 0
	err = s.cleanPages(ctx, query, func(tx *db.Transaction, ref *db.DocumentRef) error {
		count++
		if count == 2 {
			return failure
		}
		return tx.Delete(ref)
	})
	if !errors.Is(err, failure) {
		t.Fatalf("cleanup returned %v", err)
	}
	if docs, err := jobs.Documents(ctx).GetAll(); err != nil || len(docs) != 3 {
		t.Fatalf("aborted page left %d jobs: %v", len(docs), err)
	}
	if _, err := jobs.Doc("b").Update(ctx, []db.Update{{Path: "Epoch", Value: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Purge(ctx, summaryDomainEntitySummarization.Job{GroupID: "group", Epoch: 2}); err != nil {
		t.Fatal(err)
	}
	docs, err := jobs.Documents(ctx).GetAll()
	if err != nil || len(docs) != 1 || docs[0].Ref.ID != "b" {
		t.Fatalf("cleanup did not preserve the current job: %v, %v", docs, err)
	}
}
