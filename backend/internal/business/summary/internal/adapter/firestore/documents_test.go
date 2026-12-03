package firestore

import (
	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
	summaryentity "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/domain/entity/summarization"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
)

func TestSummaryDocumentBoundaryCompatibility(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires local Firestore emulator")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "summary-boundary-local-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	now := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	message := summarycontract.Message{ID: "m", EventID: "event", UserID: "actor", Text: "text", OccurredAt: now, ExpireAt: now.Add(time.Hour), Epoch: 2, EditedAt: 3}
	job := summaryentity.Job{ID: "j", GroupID: "g", Kind: "summary", RetryKey: "retry", Status: "pending", Epoch: 2, Revision: 3, Cutoff: now, ExpireAt: now.Add(time.Hour), Sources: []string{"m"}}
	root := client.Collection("boundary").Doc(fmt.Sprint(time.Now().UnixNano())).Collection("docs")
	for _, tc := range []struct {
		name     string
		old, new any
	}{{"message", message, messageDocument(message)}, {"job", job, jobDocument(job)}} {
		group := root.Doc(firestorekey.Encode(job.GroupID))
		id := job.ID
		if tc.name == "message" {
			id = firestorekey.Encode(message.ID)
		}
		left, right := group.Collection(tc.name+"old").Doc(id), group.Collection(tc.name+"new").Doc(id)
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
			var got summarycontract.Message
			if err := decodeMessage(a, &got); err != nil || !reflect.DeepEqual(got, message) {
				t.Fatal("legacy message read failed", err)
			}
		} else {
			var got summaryentity.Job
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
	client, err := firestore.NewClient(ctx, "summary-boundary-local-test")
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
	job, err := s.CreateOrGetJob(ctx, group, "new-command", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Unsend(ctx, group, "source"); err != nil {
		t.Fatal(err)
	}
	job, claimed, err := s.Claim(ctx, group, job.ID)
	if err != nil || !claimed {
		t.Fatalf("claim: %v %v", claimed, err)
	}
	if ok, err := s.CanPublish(ctx, job); err != nil || !ok {
		t.Fatalf("new job invalidated by duplicate unsend: %v", err)
	}
}

func TestRecoverPendingJobAfterMissingQueueDispatch(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "summary-recovery-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	s := Summary{Client: client, ChannelID: fmt.Sprint(time.Now().UnixNano())}
	job, err := s.CreateOrGetJob(ctx, "group", "event", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	ref := s.group("group").Collection("summaryJobs").Doc(job.ID)
	if _, err := ref.Update(ctx, []firestore.Update{{Path: "Cutoff", Value: time.Now().Add(-time.Hour)}}); err != nil {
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
		return s.MarkDone(ctx, claimed)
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

func TestJobScopeCheckedBeforeLeaseOrRecovery(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "summary-scope-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s := Summary{Client: db, ChannelID: db.Collection("tests").NewDoc().ID}
	job, err := s.CreateOrGetJob(ctx, "group", "event", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	ref := s.group("group").Collection("summaryJobs").Doc(job.ID)
	for _, field := range []string{"GroupID", "ID"} {
		doc := jobDocument(job)
		doc.Cutoff = time.Now().Add(-time.Hour)
		if field == "ID" {
			doc.ID = "other-job"
		} else {
			doc.GroupID = "other-group"
		}
		if _, err := ref.Set(ctx, doc); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateOrGetJob(ctx, "group", "event", "摘要", time.Now().UnixMilli()); err == nil {
			t.Fatal("invalid replay")
		}
		if _, ok, err := s.Claim(ctx, "group", job.ID); ok || err == nil {
			t.Fatal("invalid job claimed")
		}
		if err := s.RecoverPending(ctx, func(context.Context, string, string) error { t.Fatal("invalid job dispatched"); return nil }); err == nil {
			// The cursor can already be past the changed document. Recovery wraps at the end of a page.
			if err = s.RecoverPending(ctx, func(context.Context, string, string) error { t.Fatal("invalid job dispatched"); return nil }); err == nil {
				t.Fatal("invalid job accepted on recovery")
			}
		}
		snapshot, err := ref.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if lease, _ := snapshot.DataAt("Lease"); lease != "" {
			t.Fatal("denial mutated lease")
		}
	}
}

func TestSummaryRemainsCurrentAfterUnrelatedWithdrawal(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "summary-revision-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	s := Summary{Client: client, ChannelID: fmt.Sprint(time.Now().UnixNano())}
	now := time.Now().Add(-time.Second)
	for _, id := range []string{"source", "other"} {
		if err := s.Collect(ctx, "group", summarycontract.Message{ID: id, UserID: "actor", Text: "original", OccurredAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	job, err := s.CreateOrGetJob(ctx, "group", "command", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Unsend(ctx, "group", "unrelated"); err != nil {
		t.Fatal(err)
	}
	job, claimed, err := s.Claim(ctx, job.GroupID, job.ID)
	if err != nil || !claimed {
		t.Fatalf("claim: %v %v", claimed, err)
	}
	if current, err := s.CanPublish(ctx, job); err != nil || !current {
		t.Fatalf("unrelated withdrawal cancelled a job before it read any source: %v, %v", current, err)
	}

	if rows, err := s.Messages(ctx, job); err != nil || len(rows) != 2 {
		t.Fatalf("claimed source read: %d %v", len(rows), err)
	}
	// Empty-input summaries have a verified empty source set on subsequent reads.
	job.Result, job.Sources, job.SourceEdits = "empty", []string{}, []int64{}
	if err := s.SaveResult(ctx, job); err != nil {
		t.Fatal(err)
	}
	if current, err := s.CanPublish(ctx, job); err != nil || !current {
		t.Fatalf("empty source proof: %v, %v", current, err)
	}
	job.Result, job.Sources, job.SourceEdits = "result", []string{"source"}, []int64{0}
	if err := s.Edit(ctx, "group", "other", "changed", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveResult(ctx, job); err != nil {
		t.Fatal(err)
	}
	ref := s.group("group").Collection("summaryJobs").Doc(job.ID)
	if _, err := ref.Update(ctx, []firestore.Update{{Path: "SourceEdits", Value: firestore.Delete}}); err != nil {
		t.Fatal(err)
	}
	if current, err := s.CanPublish(ctx, job); err == nil || current {
		t.Fatalf("cached result without source proof: %v, %v", current, err)
	}
	if _, err := ref.Update(ctx, []firestore.Update{{Path: "SourceEdits", Value: job.SourceEdits}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Unsend(ctx, "group", "other"); err != nil {
		t.Fatal(err)
	}
	if current, err := s.CanPublish(ctx, job); err != nil || !current {
		t.Fatalf("unrelated edit or withdrawal invalidated the selected sources: %v, %v", current, err)
	}
	if err := s.Edit(ctx, "group", "source", "changed", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if current, err := s.CanPublish(ctx, job); err != nil || current {
		t.Fatalf("edited source was still publishable: %v, %v", current, err)
	}
	if err := s.Unsend(ctx, "group", "source"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveResult(ctx, job); err != nil {
		t.Fatal(err)
	}
	if current, err := s.CanPublish(ctx, job); err != nil || current {
		t.Fatalf("withdrawn source could be restored by a worker: %v, %v", current, err)
	}
}

func TestSummaryLeaseTakeoverAndExpiryBlockPublication(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "summary-lease-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	s := Summary{Client: client, ChannelID: fmt.Sprint(time.Now().UnixNano())}
	job, err := s.CreateOrGetJob(ctx, "group", "command", "摘要", time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if current, err := s.CanPublish(ctx, job); err == nil || current {
		t.Fatal("unclaimed publication allowed")
	}
	if err := s.MarkDone(ctx, job); err == nil {
		t.Fatal("unclaimed completion allowed")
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
	if _, err := ref.Update(ctx, []firestore.Update{{Path: "LeaseUntil", Value: past}}); err != nil {
		t.Fatal(err)
	}
	if rows, err := s.Messages(ctx, first); err == nil || len(rows) != 0 {
		t.Fatal("expired worker read sources")
	}
	if current, err := s.CanPublish(ctx, first); err == nil || current {
		t.Fatalf("an expired lease allowed publication: %v, %v", current, err)
	}
	if err := s.MarkDone(ctx, first); err == nil {
		t.Fatal("expired worker completed job before takeover")
	}
	second, claimed, err := s.Claim(ctx, job.GroupID, job.ID)
	if err != nil || !claimed || second.Lease == first.Lease || second.RetryKey != first.RetryKey {
		t.Fatalf("takeover must change lease and keep delivery identity: %v, %v", claimed, err)
	}
	first.Result, first.SourceEdits = "stale result", []int64{}
	if err := s.SaveResult(ctx, first); err == nil {
		t.Fatal("superseded worker saved a result")
	}
	if err := s.MarkDone(ctx, first); err == nil {
		t.Fatal("superseded worker completed the job")
	}
	if current, err := s.CanPublish(ctx, second); err != nil || !current {
		t.Fatalf("superseded worker affected replacement: %v, %v", current, err)
	}
	if _, err := ref.Update(ctx, []firestore.Update{{Path: "ExpireAt", Value: past}}); err != nil {
		t.Fatal(err)
	}
	if current, err := s.CanPublish(ctx, second); err != nil || current {
		t.Fatalf("expired job reached the publication gate: %v, %v", current, err)
	}
}

func TestCleanupPageFailureIsAtomicAndReplayUsesCurrentSelection(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "summary-cleanup-test")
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
	err = s.cleanPages(ctx, query, nil, func(tx *firestore.Transaction, ref *firestore.DocumentRef) error {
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
	if _, err := jobs.Doc("b").Update(ctx, []firestore.Update{{Path: "Epoch", Value: 2}}); err != nil {
		t.Fatal(err)
	}
	job := summaryentity.Job{ID: "cleanup", GroupID: "group", Kind: "purge", Status: "pending", Epoch: 2, ExpireAt: time.Now().Add(time.Hour)}
	ref := jobs.Doc(job.ID)
	if _, err := ref.Set(ctx, jobDocument(job)); err != nil {
		t.Fatal(err)
	}
	current, ok, err := s.Claim(ctx, job.GroupID, job.ID)
	if err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	groupRef := s.group(job.GroupID)
	if _, err := groupRef.Set(ctx, chatState{Epoch: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.PurgePriorEpochs(ctx, current); err == nil {
		t.Fatal("future cleanup epoch authorized")
	}
	if _, err := groupRef.Set(ctx, chatState{Epoch: 2}); err != nil {
		t.Fatal(err)
	}
	if allowed, err := s.CanPublish(ctx, current); err != nil || allowed {
		t.Fatalf("purge lease authorized publication: %v %v", allowed, err)
	}
	for _, invalid := range []summaryentity.Job{job, {ID: current.ID, GroupID: current.GroupID, Epoch: 3, Lease: current.Lease}, {ID: current.ID, GroupID: current.GroupID, Epoch: 2, Lease: "expired-holder"}} {
		if err := s.PurgePriorEpochs(ctx, invalid); err == nil {
			t.Fatal("unauthorized cleanup")
		}
		if docs, err := jobs.Documents(ctx).GetAll(); err != nil || len(docs) != 4 {
			t.Fatalf("denial changed cleanup targets: %v %v", docs, err)
		}
	}
	if err := s.PurgePriorEpochs(ctx, current); err != nil {
		t.Fatal(err)
	}
	docs, err := jobs.Documents(ctx).GetAll()
	if err != nil || len(docs) != 2 || docs[0].Ref.ID != "b" || docs[1].Ref.ID != job.ID {
		t.Fatalf("unexpected surviving jobs: %v %v", docs, err)
	}

}
