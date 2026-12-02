package line

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
)

// Issuer identifies verified LINE Login subjects in provider-scoped bindings.
const Issuer = "https://access.line.me"

type Verifier struct {
	ChannelID string
	Client    *http.Client
}

func (v *Verifier) Verify(ctx context.Context, token string) (authentication.VerifiedIdentity, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	form := url.Values{"id_token": {token}, "client_id": {v.ChannelID}}
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"https://api.line.me/oauth2/v2.1/verify",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return authentication.VerifiedIdentity{}, authentication.ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := v.Client.Do(req)
	if err != nil {
		return authentication.VerifiedIdentity{}, authentication.ErrUnavailable
	}
	// The response is read-only; closing cannot commit application state.
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusUnauthorized {
		return authentication.VerifiedIdentity{}, &authentication.TokenRejection{HTTPStatus: response.StatusCode}
	}
	if response.StatusCode != http.StatusOK {
		return authentication.VerifiedIdentity{}, authentication.ErrUnavailable
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Subject  string `json:"sub"`
		Audience string `json:"aud"`
		Expires  int64  `json:"exp"`
		Name     string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&claims); err != nil {
		return authentication.VerifiedIdentity{}, authentication.ErrInvalidResponse
	}
	validChannel := claims.Issuer == Issuer && claims.Audience == v.ChannelID
	validUser := claims.Subject != "" && claims.Expires > time.Now().Unix()
	if !validChannel || !validUser {
		return authentication.VerifiedIdentity{}, authentication.ErrInvalidClaims
	}
	return authentication.VerifiedIdentity{Subject: claims.Subject, Name: claims.Name, ExpiresAt: time.Unix(claims.Expires, 0)}, nil
}
