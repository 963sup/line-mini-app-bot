package identityhttp

import (
	"encoding/json"
	"errors"
	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"

	"github.com/963sup/line-mini-app-bot/internal/business/identity/application/session"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

const sessionCookie = "__Host-session"

func (a *Authenticator) sessionReady(w http.ResponseWriter) bool {
	w.Header().Set("Cache-Control", "no-store")
	if a.Sessions == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "登入服務尚未設定。")
		return false
	}
	return true
}

func sessionOrigin(w http.ResponseWriter, r *http.Request) bool {
	// Cloud Run terminates TLS before Go. Never trust X-Forwarded-Host or arbitrary origins.
	if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != "https://"+r.Host || http.NewCrossOriginProtection().Check(r) != nil {
		httptransport.WriteAPIError(w, 403, "forbidden", "請從原網站操作。")
		return false
	}
	return true
}

func (a *Authenticator) sessionError(w http.ResponseWriter, err error) {
	if errors.Is(err, session.ErrCSRF) || errors.Is(err, identitydomain.ErrInactiveAccount) {
		httptransport.WriteAPIError(w, 403, "forbidden", "請重新驗證後再操作。")
		return
	}
	if errors.Is(err, session.ErrInvalid) {
		httptransport.WriteAPIError(w, 401, "unauthenticated", "登入已失效，請重新驗證。")
		return
	}
	httptransport.WriteAPIError(w, 503, "unavailable", "暫時無法讀取登入狀態。")
}

func (a *Authenticator) authenticateSession(w http.ResponseWriter, r *http.Request) (session.Session, bool) {
	if !a.sessionReady(w) {
		return session.Session{}, false
	}
	cookies := r.CookiesNamed(sessionCookie)
	if len(cookies) != 1 {
		a.sessionError(w, session.ErrInvalid)
		return session.Session{}, false
	}
	value, err := a.Sessions.Load(r.Context(), cookies[0].Value)
	if err != nil {
		a.sessionError(w, err)
		return session.Session{}, false
	}
	unsafe := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
	if unsafe && !sessionOrigin(w, r) {
		return session.Session{}, false
	}
	tokens := r.Header.Values("X-CSRF-Token")
	// The frontend sends its session-bound token on reads too, preventing stale tabs
	// from displaying a different account's data after another tab replaces the cookie.
	if unsafe || len(tokens) > 0 {
		if len(tokens) != 1 || !value.CheckCSRF(tokens[0]) {
			httptransport.WriteAPIError(w, 403, "forbidden", "請重新驗證後再操作。")
			return session.Session{}, false
		}
	}
	return value, true
}

func (a *Authenticator) createSession(w http.ResponseWriter, r *http.Request) {
	if !a.sessionReady(w) || !sessionOrigin(w, r) {
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
		return
	}
	body, err := transportSessionBody(w, r)
	if err != nil || !body {
		httptransport.WriteAPIError(w, 400, "invalid_input", "請求資料無效。")
		return
	}
	user, ok := a.verifyBearer(w, r)
	accountID, _, ok := a.actor(w, r, user, ok)
	if !ok {
		return
	}
	previous := ""
	cookies := r.CookiesNamed(sessionCookie)
	if len(cookies) > 1 {
		a.sessionError(w, session.ErrInvalid)
		return
	}
	if len(cookies) == 1 {
		previous = cookies[0].Value
	}
	value, token, csrf, err := a.Sessions.Create(r.Context(), session.User(user), previous, accountID)
	if err != nil {
		a.sessionError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Expires: value.ExpiresAt, MaxAge: max(1, int(time.Until(value.ExpiresAt).Seconds())),
	})
	httptransport.WriteJSON(w, 200, publicapi.SessionResponse{
		User:      publicapi.CurrentUser{UserId: accountID, DisplayName: user.Name},
		CsrfToken: csrf, ExpiresAt: value.ExpiresAt,
	})
}

func transportSessionBody(w http.ResponseWriter, r *http.Request) (bool, error) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
	var value map[string]json.RawMessage
	if err := decoder.Decode(&value); err != nil {
		return false, err
	}
	if value == nil || len(value) != 0 {
		return false, nil
	}
	var trailing any
	// Require exactly one JSON object.
	err := decoder.Decode(&trailing)
	return errors.Is(err, io.EOF), nil
}

func (a *Authenticator) deleteSession(w http.ResponseWriter, r *http.Request) {
	if !a.sessionReady(w) || !sessionOrigin(w, r) {
		return
	}
	cookies := r.CookiesNamed(sessionCookie)
	if len(cookies) == 0 {
		clearSessionCookie(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Expired but not yet garbage-collected sessions can still be explicitly revoked.
	if len(cookies) != 1 || !session.ValidToken(cookies[0].Value) {
		a.sessionError(w, session.ErrInvalid)
		return
	}
	tokens := r.Header.Values("X-CSRF-Token")
	if len(tokens) != 1 {
		a.sessionError(w, session.ErrCSRF)
		return
	}
	if err := a.Sessions.Revoke(r.Context(), cookies[0].Value, tokens[0]); err != nil {
		a.sessionError(w, err)
		return
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Expires: time.Unix(1, 0), MaxAge: -1,
	})
}

func (a *Authenticator) refreshSession(w http.ResponseWriter, r *http.Request) {
	if !a.sessionReady(w) || !sessionOrigin(w, r) {
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
		return
	}
	valid, err := transportSessionBody(w, r)
	if err != nil || !valid {
		httptransport.WriteAPIError(w, 400, "invalid_input", "請求資料無效。")
		return
	}
	cookies, tokens := r.CookiesNamed(sessionCookie), r.Header.Values("X-CSRF-Token")
	if len(cookies) != 1 {
		a.sessionError(w, session.ErrInvalid)
		return
	}
	if len(tokens) != 1 {
		a.sessionError(w, session.ErrCSRF)
		return
	}
	current, ok := a.authenticateSession(w, r)
	if !ok {
		return
	}
	accountID, _, ok := a.actor(w, r, authentication.Principal(current.User), true)
	if !ok {
		return
	}
	value, err := a.Sessions.Refresh(r.Context(), cookies[0].Value, tokens[0], accountID)
	if err != nil {
		a.sessionError(w, err)
		return
	}
	// Commit first; never emit cookies from the retryable transaction callback.
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: cookies[0].Value, Path: "/", Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Expires: value.ExpiresAt, MaxAge: max(1, int(time.Until(value.ExpiresAt).Seconds())),
	})
	httptransport.WriteJSON(w, 200, publicapi.SessionResponse{
		User:      publicapi.CurrentUser{UserId: accountID, DisplayName: value.User.Name},
		CsrfToken: tokens[0], ExpiresAt: value.ExpiresAt,
	})
}
