package objecthttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	objectapp "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/dto"
)

type prepareTemplates struct {
	calls int
	size  int
	actor string
}

func (p *prepareTemplates) PrepareTemplate(_ context.Context, actor string, in objectapp.DraftPreparation) ([]objectdto.Candidate, error) {
	p.calls++
	p.size = len(in.Data)
	p.actor = actor
	return []objectdto.Candidate{{Name: "基面處理", Quote: "推導建議"}}, nil
}

func TestPrepareTemplateHTTP(t *testing.T) {
	p := &prepareTemplates{}
	writes := &store{}
	invoke := func(body string, denied bool) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		Register(mux, &objectapp.Service{TemplatePreparer: p, Store: writes}, auth{deny: denied})
		request := httptest.NewRequest("POST", "/api/v1/object-template-drafts", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}
	for _, tc := range []struct {
		body   string
		denied bool
		status int
	}{
		{`{"source":"procedure","name":"防水"}`, true, 401},
		{`{"source":"procedure"}`, false, 400},
		{`{"source":"procedure","name":"防水","actor":"other"}`, false, 400},
		{`{"source":"procedure","name":"防水"}`, false, 200},
	} {
		rr := invoke(tc.body, tc.denied)
		if rr.Code != tc.status || rr.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(rr.Code, rr.Body.String())
		}
	}
	if p.calls != 1 || p.actor != "A" || writes.calls != 0 {
		t.Fatal("preparation must not write", p.calls, writes.calls)
	}
	data := make([]byte, 70000)
	body, err := json.Marshal(map[string]any{"source": "document", "filename": "test.txt", "data": data})
	if err != nil {
		t.Fatal(err)
	}
	rr := invoke(string(body), false)
	if rr.Code != 200 || p.size != len(data) {
		t.Fatal(rr.Code, rr.Body.String(), p.size)
	}
}

type draftActor string

func (a draftActor) Authenticate(w http.ResponseWriter, _ *http.Request) (string, string, bool) {
	if a == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return "", "", false
	}
	return string(a), "", true
}

func TestTemplateDraftAuthorizationDoesNotPersist(t *testing.T) {
	provider, writes := &prepareTemplates{}, &store{}
	service := &objectapp.Service{TemplatePreparer: provider, Store: writes}
	call := func(actor draftActor, body string, status int) {
		t.Helper()
		mux := http.NewServeMux()
		Register(mux, service, actor)
		request := httptest.NewRequest(http.MethodPost, "/api/v1/object-template-drafts", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, request)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("actor %s: %d %s", actor, w.Code, w.Body)
		}
	}
	const draft = `{"source":"procedure","name":"防水"}`
	call("", draft, http.StatusUnauthorized)
	call("A", `{"source":"procedure","name":"防水","ownerId":"B"}`, http.StatusBadRequest)
	if provider.calls != 0 || writes.calls != 0 {
		t.Fatal("a denied draft reached the provider or store")
	}
	call("A", draft, http.StatusOK)
	if provider.actor != "A" {
		t.Fatal("trusted actor missing")
	}
	call("B", draft, http.StatusOK)
	if provider.actor != "B" || provider.calls != 2 || writes.calls != 0 {
		t.Fatal("draft was attributed to another caller or wrote permanent data")
	}
}
