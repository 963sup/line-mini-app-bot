package attendancehttp

import (
	"context"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
)

func testAuthenticator(client *http.Client) *composition.Authenticator {
	auth := composition.NewAuthenticator("123", "", &lineplatform.Verifier{ChannelID: "123", Client: client})
	auth.BindAccounts(func(_ context.Context, verified string) (string, error) { return verified, nil }, nil)
	return auth
}

type memberTransport func(*http.Request) (*http.Response, error)

func (f memberTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
