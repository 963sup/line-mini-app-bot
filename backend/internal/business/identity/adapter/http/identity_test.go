package identityhttp

import (
	"context"
	"encoding/json"
	"fmt"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
)

type rejectedVerifier struct{ err error }

func (v rejectedVerifier) Verify(context.Context, string) (authentication.VerifiedIdentity, error) {
	return authentication.VerifiedIdentity{}, v.err
}

func TestRejectedTokenMessageDoesNotExposeProviderDetail(t *testing.T) {
	for _, tc := range []struct {
		err        error
		diagnostic string
	}{
		{&authentication.TokenRejection{HTTPStatus: 400}, "LINE HTTP 400"},
		{&authentication.TokenRejection{HTTPStatus: 401}, "LINE HTTP 401"},
		{fmt.Errorf("%w: private@example.com private-token", authentication.ErrRejectedToken), ""},
	} {
		a := Authenticator{ChannelID: "123", Verifier: rejectedVerifier{tc.err}}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set("Authorization", "Bearer private-token")
		res := httptest.NewRecorder()
		a.GetCurrentUser(res, req)
		if res.Code != 401 || strings.Contains(res.Body.String(), "private") || strings.Contains(res.Body.String(), "identity token rejected") {
			t.Fatalf("unsafe rejection response: %s", res.Body.String())
		}
		if tc.diagnostic != "" && !strings.Contains(res.Body.String(), tc.diagnostic) {
			t.Fatal("safe provider status lost")
		}
	}
}

func TestAmbiguousBearerDeniedBeforeIdentityLookup(t *testing.T) {
	a := Authenticator{ChannelID: "123"}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	r.Header.Add("Authorization", "Bearer first")
	r.Header.Add("Authorization", "Bearer second")
	w := httptest.NewRecorder()
	a.GetCurrentUser(w, r)
	if w.Code != 401 {
		t.Fatalf("got %d", w.Code)
	}
}

func TestPublicConfigDisclosesOnlyLIFFIdentifier(t *testing.T) {
	for _, id := range []string{"", "configured-client"} {
		mux := http.NewServeMux()
		httpapi.RegisterIdentity(mux, &Authenticator{LIFFID: id, ChannelID: "internal-channel"})
		r := httptest.NewRequest(http.MethodGet, "/api/v1/miniapp/config", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if id == "" {
			if w.Code != 503 || strings.Contains(w.Body.String(), "internal-channel") {
				t.Fatalf("unexpected unconfigured response: %d %s", w.Code, w.Body.String())
			}
			continue
		}
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 || len(result) != 1 || result["liffId"] != id {
			t.Fatalf("unexpected public configuration: %d %s", w.Code, w.Body.String())
		}
	}
}
