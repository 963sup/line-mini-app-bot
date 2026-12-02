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
	summarydb "github.com/963sup/line-mini-app-bot/internal/business/summary/adapter/firestore"
	summaryhttp "github.com/963sup/line-mini-app-bot/internal/business/summary/adapter/http/summarization"
	summaryapp "github.com/963sup/line-mini-app-bot/internal/business/summary/application/summarization"
	"github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/messagecollection"
	"github.com/google/uuid"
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
			store := &summarydb.Summary{Client: db, ChannelID: uuid.NewString()}
			for group, body := range map[string]string{g: "本群來源", other: "其他群來源"} {
				if err := store.Collect(ctx, group, messagecollection.Message{ID: "source", UserID: "actor", Text: body, OccurredAt: time.Now().Add(-time.Second)}); err != nil {
					t.Fatal(err)
				}
			}
			job, err := store.CreateOrGetJob(ctx, g, "command", "摘要", time.Now().UnixMilli())
			if err != nil {
				t.Fatal(err)
			}
			d := &workerDelivery{group: g, retry: job.RetryKey}
			if withdraw {
				d.withdraw = func() error { return store.Unsend(ctx, g, "source") }
			}
			h := summaryhttp.SummaryWorker(&summaryapp.Service{Store: store, Model: d, Sender: d}, d)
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
			stored, err := store.CreateOrGetJob(ctx, g, "command", "摘要", time.Now().UnixMilli())
			if err != nil || stored.Status != "done" || stored.Result != "" {
				t.Fatalf("unfinished job: %s %v", stored.Status, err)
			}
		})
	}
}
