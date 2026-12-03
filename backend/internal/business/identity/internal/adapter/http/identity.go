package identityhttp

import (
	"context"
	"errors"
	"fmt"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/application"
	"net/http"
	"strings"

	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/application/session"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Authenticator struct {
	Profiles          application.Profiles
	ChannelID, LIFFID string
	Verifier          authentication.Verifier
	Sessions          *session.Service
	ResolveAccount    func(context.Context, string) (string, error)
}

func (a *Authenticator) Authenticate(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	if user, ok := authentication.FromContext(r.Context()); ok {
		return user.ID, user.Name, true
	}
	if _, err := r.Cookie(sessionCookie); err == nil || len(r.CookiesNamed(sessionCookie)) > 0 {
		value, ok := a.authenticateSession(w, r)
		return string(value.AccountID), value.User.Name, ok
	}
	user, ok := a.verifyBearer(w, r)
	return a.actor(w, r, user, ok)
}

func (a *Authenticator) AuthenticateOptional(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := authentication.FromContext(r.Context()); !ok &&
		len(r.CookiesNamed(sessionCookie)) == 0 && len(r.Header.Values("Authorization")) == 0 {
		return "", "", true
	}
	return a.Authenticate(w, r)
}

// actor converts a verified external principal at the transport boundary.
func (a *Authenticator) actor(w http.ResponseWriter, r *http.Request, p authentication.VerifiedIdentity, verified bool) (string, string, bool) {
	if !verified {
		return "", "", false
	}
	if a.ResolveAccount != nil {
		id, err := a.ResolveAccount(r.Context(), p.Subject)
		if err == nil && id != "" {
			return id, p.Name, true
		}
		if errors.Is(err, authentication.ErrAccountDenied) {
			httptransport.WriteAPIError(w, 403, "forbidden", "帳號無法使用。")
			return "", "", false
		}
	}
	httptransport.WriteAPIError(w, 503, "unavailable", "暫時無法讀取帳號。")
	return "", "", false
}

func (a *Authenticator) verifyBearer(w http.ResponseWriter, r *http.Request) (authentication.VerifiedIdentity, bool) {
	if a.ChannelID == "" {
		httptransport.WriteAPIError(w, 503, "not_configured", "MINI App 尚未設定。")
		return authentication.VerifiedIdentity{}, false
	}
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(r.Header.Values("Authorization")) != 1 || len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		httptransport.WriteAPIError(w, 401, "unauthenticated", "請先登入 LINE。")
		return authentication.VerifiedIdentity{}, false
	}
	if len(fields[1]) > 16384 {
		httptransport.WriteAPIError(w, 401, "unauthenticated", "無效的 LINE token。")
		return authentication.VerifiedIdentity{}, false
	}
	user, err := a.Verifier.Verify(r.Context(), fields[1])
	if err != nil {
		code, status, message := "unavailable", http.StatusServiceUnavailable, "暫時無法驗證 LINE 身分。"
		switch {
		case errors.Is(err, authentication.ErrRejectedToken):
			code, status, message = "unauthenticated", 401, "LINE 登入已失效，請重新登入。"
			var rejected *authentication.TokenRejection
			if errors.As(err, &rejected) && (rejected.HTTPStatus == 400 || rejected.HTTPStatus == 401) {
				message += fmt.Sprintf("（LINE HTTP %d）", rejected.HTTPStatus)
			}
		case errors.Is(err, authentication.ErrInvalidClaims):
			code, status, message = "unauthenticated", 401, "LINE 身分驗證未通過。"
		case errors.Is(err, authentication.ErrInvalidResponse):
			message = "LINE 驗證回應無效。"
		}
		httptransport.WriteAPIError(w, status, code, message)
		return authentication.VerifiedIdentity{}, false
	}
	return user, true
}

func (a *Authenticator) Register(mux *http.ServeMux) {
	httpapi.RegisterIdentity(mux, a)
}

func (a *Authenticator) GetMiniAppConfig(w http.ResponseWriter, r *http.Request) {
	if a.LIFFID == "" {
		httptransport.WriteAPIError(w, 503, "not_configured", "MINI App 尚未設定。")
		return
	}
	httptransport.WriteJSON(w, 200, publicapi.MiniAppConfig{LiffId: a.LIFFID})
}

func (a *Authenticator) GetCurrentUser(w http.ResponseWriter, r *http.Request) {
	user, name, ok := a.Authenticate(w, r)
	if ok {
		httptransport.WriteJSON(w, 200, publicapi.CurrentUser{UserId: user, DisplayName: name})
	}
}

func (a *Authenticator) CreateSession(w http.ResponseWriter, r *http.Request, _ publicapi.CreateSessionParams) {
	a.createSession(w, r)
}

func (a *Authenticator) RefreshSession(w http.ResponseWriter, r *http.Request, _ publicapi.RefreshSessionParams) {
	a.refreshSession(w, r)
}

func (a *Authenticator) DeleteSession(w http.ResponseWriter, r *http.Request, _ publicapi.DeleteSessionParams) {
	a.deleteSession(w, r)
}
