package attendancehttp

import (
	"context"
	"net/http"

	identityhttp "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/http"
	identityline "github.com/963sup/line-mini-app-bot/internal/platform/line"
)

func testAuthenticator(client *http.Client) *identityhttp.Authenticator {
	return &identityhttp.Authenticator{ResolveAccount: func(_ context.Context, verified string) (string, error) { return verified, nil }, ChannelID: "123", Verifier: &identityline.Verifier{ChannelID: "123", Client: client}}
}
