//go:build perfbaseline

package firestore_test

import (
	"context"
	"encoding/json"
	"fmt"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
	summarycomposition "github.com/963sup/line-mini-app-bot/internal/business/summary/composition"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/milestone"
	milestonecomposition "github.com/963sup/line-mini-app-bot/internal/business/milestone/composition"

	"cloud.google.com/go/firestore"
	pb "cloud.google.com/go/firestore/apiv1/firestorepb"

	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/firestore"
	projectsource "github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/repository"
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application"

	searchcomposition "github.com/963sup/line-mini-app-bot/internal/business/search/composition"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/stats"
)

type profileRPC struct {
	rpcs, documents, writes, transactions, retries atomic.Int64
}

func (*profileRPC) TagRPC(ctx context.Context, _ *stats.RPCTagInfo) context.Context   { return ctx }
func (*profileRPC) TagConn(ctx context.Context, _ *stats.ConnTagInfo) context.Context { return ctx }
func (*profileRPC) HandleConn(context.Context, stats.ConnStats)                       {}
func (p *profileRPC) HandleRPC(_ context.Context, event stats.RPCStats) {
	switch e := event.(type) {
	case *stats.Begin:
		p.rpcs.Add(1)
	case *stats.OutPayload:
		switch m := e.Payload.(type) {
		case *pb.BeginTransactionRequest:
			p.transactions.Add(1)
			if len(m.GetOptions().GetReadWrite().GetRetryTransaction()) > 0 {
				p.retries.Add(1)
			}
		case *pb.CommitRequest:
			p.writes.Add(int64(len(m.Writes)))
		}
	case *stats.InPayload:
		switch m := e.Payload.(type) {
		case *pb.Document:
			p.documents.Add(1)
		case *pb.BatchGetDocumentsResponse:
			if m.GetFound() != nil {
				p.documents.Add(1)
			}
		case *pb.RunQueryResponse:
			if m.GetDocument() != nil {
				p.documents.Add(1)
			}
		}
	}
}

func (p *profileRPC) snapshot() [5]int64 {
	return [5]int64{p.rpcs.Load(), p.documents.Load(), p.writes.Load(), p.transactions.Load(), p.retries.Load()}
}

type profileExternal struct{ model, payload, push int }

func (p *profileExternal) Summarize(_ context.Context, text string) (string, error) {
	p.model++
	p.payload += len(text)
	return "測試摘要 [S1]", nil
}

func (p *profileExternal) Send(context.Context, string, string, string) error {
	p.push++
	return nil
}

// Opt in explicitly: this measures a fresh, single-client loopback emulator.
// It counts returned documents (not billed reads or index entries).
func performanceClient(t *testing.T) (context.Context, *firestore.Client, *profileRPC) {
	t.Helper()
	if os.Getenv("LINE_PERF_BASELINE") != "1" {
		t.Skip("set LINE_PERF_BASELINE=1 to measure emulator workloads")
	}
	host := os.Getenv("FIRESTORE_EMULATOR_HOST")
	address, _, err := net.SplitHostPort(host)
	if err != nil || !net.ParseIP(address).IsLoopback() {
		t.Fatal("requires a numeric loopback Firestore emulator address")
	}
	ctx := metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer owner")
	trace := &profileRPC{}
	conn, err := grpc.NewClient(host, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(trace))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	client, err := firestore.NewClient(ctx, "line-performance", option.WithGRPCConn(conn))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return ctx, client, trace
}

func TestEmulatorPerformanceBaseline(t *testing.T) {
	ctx, client, trace := performanceClient(t)
	for _, size := range []int{10, 100} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			channel := fmt.Sprintf("perf-%d-%d", size, time.Now().UnixNano())
			root := client.Collection("channels").Doc(channel)
			actor := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
			rid, pid := fmt.Sprintf("%032x", 1), strings.Repeat("f", 32)
			parent := root.Collection("repositories").Doc(rid)
			project := root.Collection("users").Doc(actor).Collection("projects").Doc(pid)
			ps := &projectdb.Store{Access: projectAccessFixture(t, client, actor), Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel}
			rs := repocomposition.New(client, channel, repocomposition.Dependencies{CountIssues: issuecomposition.RepositoryIssueCounts, CountDiscussions: discussioncomposition.CountRepositoryDiscussions, CountMilestones: milestonecomposition.CountRepositoryMilestones, CountProjects: ps.CountRepositoryProjects})
			repositories := rs
			proj := &projectapp.Service{Store: ps, Sources: projectsource.Sources{Lookup: repositories.LookupVisibleReference}}
			statsMux := http.NewServeMux()
			repocomposition.Register(statsMux, rs, auth{})
			search := searchcomposition.Repositories(rs)
			external := &profileExternal{}
			summaries := summarycomposition.New(client, channel, summarycomposition.Dependencies{Model: external, Sender: external})
			now := time.Now().Add(-time.Minute).UTC()
			batch := client.Batch()
			batch.Set(project, map[string]any{"visibility": "private", "baseRole": "none", "schemaVersion": 1, "id": pid, "ownerId": actor, "defaultRepositoryId": rid, "title": "Project", "creatorId": actor, "version": 1, "createdAt": now, "updatedAt": now})
			batch.Set(project.Collection("linkedRepositories").Doc(rid), map[string]any{"repositoryKey": firestorekey.Encode(channel, rid)})
			for i := 1; i <= size; i++ {
				id := fmt.Sprintf("%032x", i)
				name := "ordinary"
				if i == size {
					name = "needle"
				}
				batch.Set(root.Collection("repositories").Doc(id), map[string]any{"id": id, "slug": "fixture-" + id, "ownerType": "USER", "ownerId": actor, "status": "ACTIVE", "version": 1, "name": name, "visibility": "public"})
				state := "completed"
				if i == 1 {
					state = "open"
				} else if i == 2 {
					state = "in_progress"
				}
				batch.Set(parent.Collection("issues").Doc(id), map[string]any{"schemaVersion": 1, "id": id, "repositoryId": rid, "title": "Issue", "state": state})
				itemID := firestorekey.JSONDigest([]string{"project-repository-reference", pid, rid, "issue", "", id})[:32]
				batch.Set(project.Collection("items").Doc(itemID), map[string]any{"schemaVersion": 2, "id": itemID, "projectId": pid, "itemStatus": "todo", "sourceRepositoryId": rid, "sourceType": "issue", "sourceId": id, "createdBy": actor, "createdAt": now})
			}
			if _, err := batch.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			for i := range size {
				if err := summaries.Collect(ctx, "group", summarycontract.Message{ID: fmt.Sprint(i), UserID: actor, Text: "test message", OccurredAt: now.Add(time.Duration(i) * time.Millisecond)}); err != nil {
					t.Fatal(err)
				}
			}
			measurePath(t, trace, "Project", func(_ int) error {
				p, err := proj.Get(ctx, actor, "user", actor, pid)
				if err == nil && (p.IssueCount != int64(size) || p.CompletedIssueCount != int64(size-2)) {
					return fmt.Errorf("wrong project counts: %+v", p)
				}
				return err
			})
			measurePath(t, trace, "Repository", func(_ int) error {
				req := httptest.NewRequest(http.MethodGet, "/api/v1/repositories/"+rid+"/statistics", nil)
				req.Header.Set("X-Test-Actor", actor)
				res := httptest.NewRecorder()
				statsMux.ServeHTTP(res, req)
				if res.Code != http.StatusOK {
					return fmt.Errorf("statistics: %d", res.Code)
				}
				var s publicapi.RepositoryStatistics
				err := json.Unmarshal(res.Body.Bytes(), &s)
				if err == nil && (s.TotalOpenIssues != 2 || s.OpenIssues != 1 || s.InProgressIssues != 1 || s.CompletedIssues != int64(size-2) || s.Projects != 1) {
					return fmt.Errorf("wrong repository counts: %+v", s)
				}
				return err
			})
			measurePath(t, trace, "Explore", func(_ int) error {
				cursor, found := "", 0
				for {
					p, err := search.Search(ctx, actor, "repository", "needle", cursor)
					if err != nil {
						return err
					}
					found += len(p.Items)
					cursor = p.NextCursor
					if cursor == "" {
						break
					}
				}
				if found != 1 {
					return fmt.Errorf("wrong search count: %d", found)
				}
				return nil
			})
			measurePath(t, trace, "Summary", func(i int) error {
				j, err := summaries.CreateOrGetJob(ctx, "group", fmt.Sprint(i), "摘要", time.Now().UnixMilli())
				if err != nil {
					return err
				}
				return summaries.Run(ctx, j.GroupID, j.ID)
			})
			if external.push != 21 || external.model != 21 {
				t.Fatalf("unexpected model/push counts: %+v", external)
			}
			t.Logf("Summary stub calls per job: model=1 push=1 input_bytes=%d (tokens not measured)", external.payload/21)
		})
	}
}

// Isolate the actual projection and also measure it through the authorized detail read.
func TestMilestoneCountBaseline(t *testing.T) {
	ctx, client, trace := performanceClient(t)
	for _, size := range []int{0, 10, 100, 1000, 5000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			channel := client.Collection("channels").NewDoc()
			rid := strings.Repeat("1", 32)
			parent := channel.Collection("repositories").Doc(rid)
			actor := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
			_, err := parent.Create(ctx, map[string]any{"id": rid, "slug": "fixture-" + rid, "visibility": "private", "ownerType": "USER", "ownerId": actor, "status": "ACTIVE", "version": 1})
			if err != nil {
				t.Fatal(err)
			}
			repos := repocomposition.New(client, channel.ID, repocomposition.Dependencies{})
			service := milestonecomposition.New(client, channel.ID, milestonecomposition.Dependencies{
				ResolveScope: repos.ContentScope, AllowsRepository: repos.AllowsRepository, CountIssues: issuecomposition.MilestoneIssueCounts,
			})
			m, err := service.Create(ctx, actor, rid, "milestone-baseline-key", milestone.Content{Title: "Baseline"})
			if err != nil {
				t.Fatal(err)
			}
			// One additional completed issue belongs to a different milestone.
			batch := client.Batch()
			states := []string{"open", "in_progress", "completed"}
			for i := 0; i <= size; i++ {
				id := fmt.Sprintf("%032x", i+1)
				target, state := m.ID, states[i%len(states)]
				if i == size {
					target, state = "other", "completed"
				}
				batch.Set(parent.Collection("issues").Doc(id), map[string]any{
					"schemaVersion": 1, "id": id, "repositoryId": rid, "milestoneId": target, "state": state,
				})
				if (i+1)%400 == 0 || i == size {
					if _, err := batch.Commit(ctx); err != nil {
						t.Fatal(err)
					}
					batch = client.Batch()
				}
			}
			measurePath(t, trace, "count", func(_ int) error {
				return client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
					c, err := issuecomposition.MilestoneIssueCounts(tx, parent, m.ID)
					if err == nil && (c.Open != int64((size+2)/3) || c.InProgress != int64((size+1)/3) || c.Completed != int64(size/3)) {
						return fmt.Errorf("unexpected issue counts: %+v", c)
					}
					return err
				}, firestore.ReadOnly)
			})
			measurePath(t, trace, "detail", func(_ int) error {
				request, cancel := context.WithTimeout(ctx, 12*time.Second)
				defer cancel()
				item, err := service.Get(request, actor, rid, m.ID)
				if err == nil && (item.IssueCount != int64(size) || item.CompletedIssueCount != int64(size/3)) {
					return fmt.Errorf("unexpected milestone counts: %+v", item)
				}
				return err
			})
		})
	}
}

func measurePath(t *testing.T, trace *profileRPC, name string, run func(int) error) {
	t.Helper()
	if err := run(-1); err != nil {
		t.Fatalf("%s warmup: %v", name, err)
	}
	before := trace.snapshot()
	var startMemory, endMemory runtime.MemStats
	runtime.ReadMemStats(&startMemory)
	var samples [20]time.Duration
	for i := range samples {
		at := time.Now()
		if err := run(i); err != nil {
			t.Fatalf("%s sample: %v", name, err)
		}
		samples[i] = time.Since(at)
	}
	runtime.ReadMemStats(&endMemory)
	slices.Sort(samples[:])
	after := trace.snapshot()
	t.Logf("%s p50=%s p95=%s RPC/op=%.1f docs/op=%.1f writes/op=%.1f tx-begins/op=%.1f retry-begins/op=%.1f client-alloc-B/op=%d", name, samples[9], samples[18],
		float64(after[0]-before[0])/20, float64(after[1]-before[1])/20, float64(after[2]-before[2])/20, float64(after[3]-before[3])/20, float64(after[4]-before[4])/20, (endMemory.TotalAlloc-startMemory.TotalAlloc)/20)
}
