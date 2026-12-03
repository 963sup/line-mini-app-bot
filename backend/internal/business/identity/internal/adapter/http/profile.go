package identityhttp

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func (a *Authenticator) profileActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	actor, _, ok := a.Authenticate(w, r)
	if !ok {
		return "", false
	}
	if a.Profiles == nil {
		httptransport.WriteAPIError(w, 503, "unavailable", "帳戶設定暫時無法使用。")
		return "", false
	}
	return actor, true
}

func profileFailure(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, domain.ErrProfileNotFound):
		httptransport.WriteAPIError(w, 404, "not_found", "找不到個人檔案。")
	case errors.Is(err, domain.ErrInactiveAccount):
		httptransport.WriteAPIError(w, 403, "forbidden", "帳號無法使用。")
	case errors.Is(err, domain.ErrInvalidProfile):
		httptransport.WriteAPIError(w, 400, "invalid_input", "請確認帳號名稱、個人資料與偏好。")
	case errors.Is(err, domain.ErrProfileConflict):
		httptransport.WriteAPIError(w, 409, "conflict", "設定版本已變更，或該名稱已有帳號使用。")
	default:
		httptransport.WriteAPIError(w, 503, "unavailable", "暫時無法讀取帳戶設定。")
	}
	return true
}

func readProfileJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	return httptransport.ReadJSON(w, r, target, "設定內容無效。")
}

func ownProfile(p domain.Profile) publicapi.OwnProfile {
	return publicapi.OwnProfile{Handle: p.Handle, DisplayName: p.DisplayName, Bio: p.Bio, Visible: p.Visible, Revision: p.Revision}
}

func (a *Authenticator) GetOwnProfile(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.profileActor(w, r)
	if !ok {
		return
	}
	p, err := a.Profiles.OwnProfile(r.Context(), actor)
	if !profileFailure(w, err) {
		httptransport.WriteJSON(w, 200, ownProfile(p))
	}
}

func (a *Authenticator) PutOwnProfile(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.profileActor(w, r)
	if !ok {
		return
	}
	var in struct {
		ExpectedRevision         *int64
		Handle, DisplayName, Bio *string
		Visible                  *bool
	}
	if !readProfileJSON(w, r, &in) {
		return
	}
	if in.ExpectedRevision == nil || in.Handle == nil || in.DisplayName == nil || in.Bio == nil || in.Visible == nil {
		profileFailure(w, domain.ErrInvalidProfile)
		return
	}
	p := domain.Profile{Attribution: domain.Attribution{Handle: *in.Handle, DisplayName: *in.DisplayName}, Bio: *in.Bio, Visible: *in.Visible, Revision: *in.ExpectedRevision + 1}
	if !profileFailure(w, a.Profiles.UpdateProfile(r.Context(), actor, *in.ExpectedRevision, p)) {
		httptransport.WriteJSON(w, 200, ownProfile(p))
	}
}

func (a *Authenticator) GetPublicProfile(w http.ResponseWriter, r *http.Request, handle string) {
	actor, ok := a.profileActor(w, r)
	if !ok {
		return
	}
	p, err := a.Profiles.PublicProfile(r.Context(), actor, handle)
	if profileFailure(w, err) {
		return
	}
	guarded := httptransport.GuardJSON(w, func() bool {
		current, ok := a.profileActor(w, r)
		if !ok {
			return false
		}
		if current != actor {
			return !profileFailure(w, domain.ErrProfileNotFound)
		}
		now, err := a.Profiles.PublicProfile(r.Context(), actor, handle)
		if err == nil && now != p {
			err = domain.ErrProfileNotFound
		}
		return !profileFailure(w, err)
	})
	httptransport.WriteJSON(guarded, 200, publicapi.PublicProfile{Handle: p.Handle, DisplayName: p.DisplayName, Bio: p.Bio})
}

func preferences(p domain.Preferences) publicapi.AccountPreferences {
	return publicapi.AccountPreferences{Locale: publicapi.AccountPreferencesLocale(p.Locale), TimeZone: p.TimeZone, Revision: p.Revision}
}
func (a *Authenticator) GetOwnPreferences(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.profileActor(w, r)
	if !ok {
		return
	}
	p, err := a.Profiles.Preferences(r.Context(), actor)
	if !profileFailure(w, err) {
		httptransport.WriteJSON(w, 200, preferences(p))
	}
}
func (a *Authenticator) UpdateOwnPreferences(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.profileActor(w, r)
	if !ok {
		return
	}
	var in struct {
		ExpectedRevision *int64
		Locale, TimeZone json.RawMessage
	}
	if !readProfileJSON(w, r, &in) {
		return
	}
	if in.ExpectedRevision == nil || *in.ExpectedRevision < 0 {
		profileFailure(w, domain.ErrInvalidProfile)
		return
	}
	locale, ok := preferenceValue(in.Locale)
	zone, valid := preferenceValue(in.TimeZone)
	if !ok || !valid {
		profileFailure(w, domain.ErrInvalidProfile)
		return
	}
	p, err := a.Profiles.UpdatePreferences(r.Context(), actor, *in.ExpectedRevision, locale, zone)
	if !profileFailure(w, err) {
		httptransport.WriteJSON(w, 200, preferences(p))
	}
}

func preferenceValue(value json.RawMessage) (*string, bool) {
	if len(value) == 0 {
		return nil, true
	}
	var result *string
	err := json.Unmarshal(value, &result)
	return result, err == nil && result != nil
}
