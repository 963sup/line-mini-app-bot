package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
	summarycomposition "github.com/963sup/line-mini-app-bot/internal/business/summary/composition"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type workerDelivery struct {
	group             string
	modelCalls, sends int
	retry             string
	withdraw          func() error
}

func (d *workerDelivery) Verify(_ context.Context, token string) error {
	if token != "worker" {
		return errors.New("unknown worker")
	}
	return nil
}

func (d *workerDelivery) Summarize(_ context.Context, input string) (string, error) {
	d.modelCalls++
	if !strings.Contains(input, "本群來源") || strings.Contains(input, "其他群來源") {
		return "", errors.New("invalid source scope")
	}
	if d.withdraw != nil {
		if err := d.withdraw(); err != nil {
			return "", err
		}
	}
	return "決定 [S1]", nil
}

func (d *workerDelivery) Send(_ context.Context, group, result, retry string) error {
	if d.group != group || retry != d.retry || !strings.Contains(result, "決定 [S1]") {
		return errors.New("wrong delivery scope")
	}
	d.sends++
	return nil
}

func TestSummaryWorkerDeliveryAuthority(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "summary-worker-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	g, other := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("b", 32)
	for _, withdraw := range []bool{false, true} {
		t.Run(fmt.Sprintf("withdraw_%t", withdraw), func(t *testing.T) {
			d := &workerDelivery{}
			channel := uuid.NewString()
			store := summarycomposition.New(db, channel, summarycomposition.Dependencies{Model: d, Sender: d})
			for group, body := range map[string]string{g: "本群來源", other: "其他群來源"} {
				if err := store.Collect(ctx, group, summarycontract.Message{ID: "source", UserID: "actor", Text: body, OccurredAt: time.Now().Add(-time.Second)}); err != nil {
					t.Fatal(err)
				}
			}
			job, err := store.CreateOrGetJob(ctx, g, "command", "摘要", time.Now().UnixMilli())
			if err != nil {
				t.Fatal(err)
			}
			d.group, d.retry = g, job.RetryKey
			if withdraw {
				d.withdraw = func() error { return store.Unsend(ctx, g, "source") }
			}
			h := store.Worker(d)
			call := func(group, token string, want int) {
				t.Helper()
				req := httptest.NewRequest(http.MethodPost, "/internal/summary", strings.NewReader(fmt.Sprintf(`{"group":%q,"id":%q}`, group, job.ID)))
				req.Header.Set("Authorization", "Bearer "+token)
				w := httptest.NewRecorder()
				h(w, req)
				if w.Code != want {
					t.Fatalf("worker returned %d, want %d", w.Code, want)
				}
			}
			call(g, "foreign", 401)
			call(other, "worker", 204)
			if d.modelCalls != 0 || d.sends != 0 {
				t.Fatal("unauthorized processing")
			}
			call(g, "worker", 204)
			call(g, "worker", 204)
			expectedSends := 1
			if withdraw {
				expectedSends = 0
			}
			if d.modelCalls != 1 || d.sends != expectedSends {
				t.Fatalf("model calls=%d sends=%d", d.modelCalls, d.sends)
			}
			stored, err := db.Collection("channels").Doc(channel).Collection("summaryGroups").Doc(firestorekey.Encode(g)).Collection("summaryJobs").Doc(job.ID).Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			data := stored.Data()
			if data["Status"] != "done" || data["Result"] != "" {
				t.Fatalf("unfinished job: status=%v, result=%q", data["Status"], data["Result"])
			}
		})
	}
}

func TestSummaryMaintenanceAuthority(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "summary-maintenance-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	group := "C" + strings.Repeat("c", 32)
	other := "C" + strings.Repeat("d", 32)
	for _, operation := range []string{"purge_prior_epochs", "recover_pending"} {
		t.Run(operation, func(t *testing.T) {
			channel, foreign := uuid.NewString(), uuid.NewString()
			delivery := &workerDelivery{}
			store := summarycomposition.New(db, channel, summarycomposition.Dependencies{Model: delivery, Sender: delivery})
			root := func(channel, group string) *firestore.DocumentRef {
				return db.Collection("channels").Doc(channel).Collection("summaryGroups").Doc(firestorekey.Encode(group))
			}
			target := root(channel, group)
			old := target.Collection("summaryMessages").Doc("old")
			current := target.Collection("summaryMessages").Doc("current")
			otherGroup := root(channel, other).Collection("summaryMessages").Doc("old")
			foreignGroup := root(foreign, group).Collection("summaryMessages").Doc("old")
			save := func(ref *firestore.DocumentRef, payload map[string]any) {
				t.Helper()
				if _, err := ref.Set(ctx, payload); err != nil {
					t.Fatal(err)
				}
			}
			save(target, map[string]any{"Epoch": 2})
			for _, ref := range []*firestore.DocumentRef{old, otherGroup, foreignGroup} {
				save(ref, map[string]any{"Epoch": 1})
			}
			save(current, map[string]any{"Epoch": 2})
			job := target.Collection("summaryJobs").Doc(firestorekey.Encode("cleanup"))
			fresh := target.Collection("summaryJobs").Doc(firestorekey.Encode("fresh"))
			foreignJob := root(foreign, group).Collection("summaryJobs").Doc(job.ID)
			seed := func(ref *firestore.DocumentRef, cutoff time.Time) {
				save(ref, map[string]any{"ID": ref.ID, "GroupID": group, "Kind": "purge", "Status": "pending",
					"Epoch": 2, "Cutoff": cutoff, "ExpireAt": time.Now().Add(time.Hour)})
			}
			seed(job, time.Now().Add(-time.Hour))
			seed(fresh, time.Now())
			seed(foreignJob, time.Now().Add(-time.Hour))
			version := func(ref *firestore.DocumentRef) time.Time {
				t.Helper()
				value, err := ref.Get(ctx)
				if err != nil {
					t.Fatal(err)
				}
				return value.UpdateTime
			}
			protected := []*firestore.DocumentRef{current, otherGroup, foreignGroup, fresh, foreignJob}
			versions := make([]time.Time, len(protected))
			for i, ref := range protected {
				versions[i] = version(ref)
			}
			originalJob, originalMessage := version(job), version(old)
			switch operation {
			case "purge_prior_epochs":
				handler := store.Worker(delivery)
				call := func(room, token string, want int) {
					t.Helper()
					request := httptest.NewRequest(http.MethodPost, "/internal/summary", strings.NewReader(fmt.Sprintf(`{"group":%q,"id":%q}`, room, job.ID)))
					request.Header.Set("Authorization", "Bearer "+token)
					response := httptest.NewRecorder()
					handler(response, request)
					if response.Code != want {
						t.Fatalf("status %d, want %d: %s", response.Code, want, response.Body)
					}
				}
				call(group, "foreign", 401)
				call(other, "worker", 204)
				if !originalJob.Equal(version(job)) || !originalMessage.Equal(version(old)) {
					t.Fatal("denied cleanup changed its job or target")
				}
				call(group, "worker", 204)
				call(group, "worker", 204)
			case "recover_pending":
				var dispatched []string
				for range 3 {
					err := store.RecoverPending(ctx, func(ctx context.Context, room, id string) error {
						dispatched = append(dispatched, room+"/"+id)
						return store.Run(ctx, room, id)
					})
					if err != nil {
						t.Fatal(err)
					}
				}
				if len(dispatched) != 1 || dispatched[0] != group+"/"+job.ID {
					t.Fatalf("unexpected recovery dispatch: %v", dispatched)
				}
			}
			if _, err := old.Get(ctx); status.Code(err) != codes.NotFound {
				t.Fatalf("old generation still exists: %v", err)
			}
			done, err := job.Get(ctx)
			if err != nil || done.Data()["Status"] != "done" {
				t.Fatalf("unfinished job: %v", err)
			}
			for i, ref := range protected {
				if !version(ref).Equal(versions[i]) {
					t.Fatalf("maintenance changed %s", ref.Path)
				}
			}
			if delivery.modelCalls != 0 || delivery.sends != 0 {
				t.Fatal("cleanup published a summary")
			}
		})
	}
}

func TestScheduledRecoveryAndTaskShareDelivery(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "scheduled-recovery-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	channel := uuid.NewString()
	group := "C" + strings.Repeat("c", 32)
	delivery := &workerDelivery{group: group}
	service := summarycomposition.New(db, channel, summarycomposition.Dependencies{Model: delivery, Sender: delivery})
	earlier := time.Now().Add(-5 * time.Minute)
	if err := service.Collect(ctx, group, summarycontract.Message{ID: "source", UserID: "actor", Text: "本群來源", OccurredAt: earlier}); err != nil {
		t.Fatal(err)
	}
	job, err := service.CreateOrGetJob(ctx, group, "command", "摘要", earlier.UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	delivery.retry = job.RetryKey
	doc := db.Collection("channels").Doc(channel).Collection("summaryGroups").Doc(firestorekey.Encode(group)).Collection("summaryJobs").Doc(job.ID)
	if _, err := doc.Update(ctx, []firestore.Update{{Path: "Cutoff", Value: earlier.Add(time.Second)}}); err != nil {
		t.Fatal(err)
	}
	handler := scheduledDelivery(func(ctx context.Context, token string) (time.Time, error) {
		return time.Now().Add(time.Minute), delivery.Verify(ctx, token)
	}, func(ctx context.Context) error { return service.RecoverPending(ctx, service.Run) }, nil)
	for _, token := range []string{"foreign", "worker", "worker"} {
		r := httptest.NewRequest("POST", "/internal/delivery", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		handler(w, r)
		if token == "foreign" {
			if w.Code != 401 || delivery.sends != 0 {
				t.Fatal("unauthorized recovery")
			}
		} else if w.Code != 204 {
			t.Fatalf("recovery status %d", w.Code)
		}
	}
	// An old queue payload arriving after recovery reuses the same receipt.
	r := httptest.NewRequest("POST", "/internal/summary", strings.NewReader(fmt.Sprintf(`{"group":%q,"id":%q}`, group, job.ID)))
	r.Header.Set("Authorization", "Bearer worker")
	w := httptest.NewRecorder()
	service.Worker(delivery)(w, r)
	if w.Code != 204 || delivery.sends != 1 || delivery.modelCalls != 1 {
		t.Fatalf("status=%d sends=%d model=%d", w.Code, delivery.sends, delivery.modelCalls)
	}
}
