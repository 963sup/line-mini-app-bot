package httptransport

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type credentialProbe struct{}

func (credentialProbe) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return "", "", false
}

func (credentialProbe) AuthenticateOptional(_ http.ResponseWriter, r *http.Request) (string, string, bool) {
	return "", "", r.Header.Get("Authorization") == ""
}

func TestAuthenticatePublicRead(t *testing.T) {
	for _, method := range []string{"GET", "HEAD", "POST", "PATCH", "DELETE", "PUT"} {
		for _, credential := range []string{"", "Bearer rejected"} {
			r := httptest.NewRequest(method, "/", nil)
			r.Header.Set("Authorization", credential)
			_, _, ok := AuthenticatePublicRead(credentialProbe{}, httptest.NewRecorder(), r)
			want := credential == "" && (method == "GET" || method == "HEAD")
			if ok != want {
				t.Errorf("%s credential %q accepted = %t, want %t", method, credential, ok, want)
			}
		}
	}
}
