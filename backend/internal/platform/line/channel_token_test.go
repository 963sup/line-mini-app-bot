package line

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type tokenVerifyTransport func(*http.Request) (*http.Response, error)

func (f tokenVerifyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVerifyChannelAccessToken(t *testing.T) {
	for _, test := range []struct {
		name, response string
		status         int
		wantError      bool
	}{
		{name: "matching channel", response: `{"client_id":"123"}`, status: 200},
		{name: "wrong channel", response: `{"client_id":"456"}`, status: 200, wantError: true},
		{name: "rejected token", response: `{}`, status: 400, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &http.Client{Transport: tokenVerifyTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != "https://api.line.me/v2/oauth/verify" || r.Method != http.MethodPost || r.ParseForm() != nil || r.Form.Get("access_token") != "secret" {
					t.Fatal("token verification sent an unexpected request")
				}
				return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.response)), Header: make(http.Header)}, nil
			})}
			err := VerifyChannelAccessToken(context.Background(), client, "secret", "123")
			if (err != nil) != test.wantError {
				t.Fatalf("unexpected verification result: %v", err)
			}
		})
	}
}
