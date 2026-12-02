package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/composition"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRoomApprovalAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-room-approval-authority")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	const requester = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const operator = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const replacement = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	const outsider = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	room, foreign := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("b", 32)
	for _, kind := range []string{"team", "repository"} {
		t.Run(kind, func(t *testing.T) {
			target, otherTarget := strings.Repeat("1", 32), strings.Repeat("2", 32)
			if kind == "team" {
				target, otherTarget = uuid.NewString(), uuid.NewString()
			}
			for _, action := range []string{"request", "approve"} {
				t.Run(action, func(t *testing.T) {
					root := db.Collection("channels").NewDoc()
					grant := root.Collection("lineGroupSetupOperators").Doc(room)
					id := uuid.NewString()
					ref := grant.Collection("bindingRequests").Doc(id)
					revoked := ""
					verify := func(_ context.Context, group, actor string) (bool, error) {
						return group == room && actor != revoked && (actor == requester || actor == operator || actor == replacement), nil
					}
					call := func(actor, group, verb, resource string, want int) {
						t.Helper()
						mux := http.NewServeMux()
						authorizationdb.RegisterRoomApprovals(mux, repositoryTestActor(actor), db, root.ID, verify)
						body := fmt.Sprintf(`{"action":%q,"kind":%q,"target":%q}`, verb, kind, resource)
						req := httptest.NewRequest(http.MethodPut, "/api/v1/groups/"+group+"/binding-requests/"+id, strings.NewReader(body))
						req.Header.Set("Content-Type", "application/json")
						w := httptest.NewRecorder()
						mux.ServeHTTP(w, req)
						if w.Code != want {
							t.Fatalf("%s %s as %s returned %d, want %d: %s", verb, kind, actor, w.Code, want, w.Body)
						}
					}
					get := func(ref *firestore.DocumentRef) *firestore.DocumentSnapshot {
						t.Helper()
						doc, err := ref.Get(ctx)
						if err != nil {
							t.Fatal(err)
						}
						return doc
					}
					call(outsider, room, action, target, http.StatusNotFound)
					call(requester, foreign, action, target, http.StatusNotFound)
					if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
						t.Fatalf("denied request was persisted: %v", err)
					}
					call(requester, room, "request", target, http.StatusNoContent)
					created := get(ref)
					if data := created.Data(); data["requester"] != requester || data["kind"] != kind || data["target"] != target || data["approver"] != nil {
						t.Fatalf("incorrect initial request: %v", data)
					}
					if action == "request" {
						call(requester, room, action, target, http.StatusNoContent)
						call(requester, room, action, otherTarget, http.StatusConflict)
						call(operator, room, action, target, http.StatusNotFound)
						revoked = requester
						call(requester, room, action, target, http.StatusNotFound)
						if !created.UpdateTime.Equal(get(ref).UpdateTime) {
							t.Fatal("duplicate, denied or changed request modified the consent record")
						}
						return
					}
					call(operator, room, "approve", target, http.StatusNotFound)
					if _, err := grant.Set(ctx, map[string]any{"userId": operator}); err != nil {
						t.Fatal(err)
					}
					call(requester, room, "approve", target, http.StatusNotFound)
					call(operator, room, "approve", otherTarget, http.StatusConflict)
					if !created.UpdateTime.Equal(get(ref).UpdateTime) {
						t.Fatal("denied approval altered an existing request")
					}
					call(operator, room, "approve", target, http.StatusNoContent)
					approved := get(ref)
					version, ok := approved.Data()["grantVersion"].(time.Time)
					if !ok || !version.Equal(get(grant).UpdateTime) || approved.Data()["approver"] != operator || approved.Data()["target"] != target {
						t.Fatalf("approval lost the resource or nomination revision: %v", approved.Data())
					}
					call(operator, room, "approve", target, http.StatusNoContent)
					revoked = operator
					call(operator, room, "approve", target, http.StatusNotFound)
					if _, err := grant.Set(ctx, map[string]any{"userId": replacement}); err != nil {
						t.Fatal(err)
					}
					call(replacement, room, "approve", target, http.StatusConflict)
					if !approved.UpdateTime.Equal(get(ref).UpdateTime) {
						t.Fatal("replay or authority change rewrote consent")
					}
				})
			}
		})
	}
}
