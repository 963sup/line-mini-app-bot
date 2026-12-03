package composition

import (
	"cloud.google.com/go/firestore"
	accountfixture "github.com/963sup/line-mini-app-bot/internal/bootstrap/testfixture"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type deliveryActor struct {
	id             string
	checks         int
	beforeDelivery func()
}

func (a *deliveryActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	a.checks++
	if a.checks == 2 && a.beforeDelivery != nil {
		a.beforeDelivery()
	}
	return a.id, "", true
}

func TestProtectedRepositoryDisclosureBeforeDelivery(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-disclosure")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	owner := uuid.NewString()
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	repos := New(db, root.ID, Dependencies{ActiveAccount: accountfixture.ActiveAccounts(t, db, owner)})
	if err := repos.CreateRepository(ctx, owner, id, "Protected", "USER", owner, "protected"); err != nil {
		t.Fatal(err)
	}
	doc := root.Collection("repositories").Doc(id)
	address := func(line string) {
		t.Helper()
		_, err := doc.Update(ctx, []firestore.Update{{Path: "address", Value: map[string]string{"countryCode": "TW", "postalCode": "100", "addressLine": line}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	actor := &deliveryActor{id: owner}
	mux := http.NewServeMux()
	Register(mux, repos, actor)
	for _, path := range []string{"/api/v1/repositories", "/api/v1/repositories/" + id, "/api/v1/owners/user/" + owner + "/repositories/protected"} {
		t.Run(path, func(t *testing.T) {
			address("Original protected address")
			read := func(hook func()) *httptest.ResponseRecorder {
				actor.checks, actor.beforeDelivery = 0, hook
				res := httptest.NewRecorder()
				mux.ServeHTTP(res, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
				return res
			}
			if res := read(nil); res.Code != 200 || !strings.Contains(res.Body.String(), "Original protected address") {
				t.Fatalf("initial read: %d %s", res.Code, res.Body)
			}
			if res := read(func() { address("Updated protected address") }); res.Code != 404 || strings.Contains(res.Body.String(), id) || strings.Contains(res.Body.String(), "protected address") {
				t.Fatalf("stale disclosure: %d %s", res.Code, res.Body)
			}
			if res := read(func() { actor.id = uuid.NewString() }); res.Code != 403 || strings.Contains(res.Body.String(), id) || strings.Contains(res.Body.String(), "protected address") {
				t.Fatalf("actor change: %d %s", res.Code, res.Body)
			}
			actor.id = owner
		})
	}
	actor.checks, actor.beforeDelivery = 0, func() { actor.id = uuid.NewString() }
	req := httptest.NewRequestWithContext(ctx, http.MethodPatch, "/api/v1/repositories/"+id, strings.NewReader(`{"expectedVersion":1,"address":{"countryCode":"TW","postalCode":"100","addressLine":"Committed address"}}`))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "Committed address") {
		t.Fatalf("write delivery: %d %s", response.Code, response.Body)
	}
	saved, err := doc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	line, err := saved.DataAt("address.addressLine")
	if err != nil || line != "Committed address" || saved.Data()["version"] != int64(2) {
		t.Fatalf("unexpected committed address or version: %v %v %v", line, saved.Data()["version"], err)
	}

}
