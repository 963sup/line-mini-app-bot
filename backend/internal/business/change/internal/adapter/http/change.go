package changehttp

import (
	"context"
	"errors"
	"net/http"
	"reflect"

	"github.com/963sup/line-mini-app-bot/internal/business/change"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Reader func(context.Context, string, string, string, string, [2]int64) (change.Diff, error)
type Handler struct {
	Auth interface {
		Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
	}
	Read Reader
}

func (h Handler) GetIssueChanges(w http.ResponseWriter, r *http.Request, repo, id string, p publicapi.GetIssueChangesParams) {
	h.compare(w, r, "issue", repo, id, p.From, p.To)
}
func (h Handler) GetWikiChanges(w http.ResponseWriter, r *http.Request, repo, id string, p publicapi.GetWikiChangesParams) {
	h.compare(w, r, "wiki", repo, id, p.From, p.To)
}
func (h Handler) compare(w http.ResponseWriter, r *http.Request, kind, repo, id string, from, to int64) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := httptransport.AuthenticatePublicRead(h.Auth, w, r)
	if !ok {
		return
	}
	if !httptransport.ValidateUniqueQuery(w, r) {
		return
	}
	if len(r.URL.Query()) != 2 || !repository.ValidResourceID(repo) || !repository.ValidResourceID(id) || from < 1 || from >= to || to > repository.MaxResourceNumber {
		httptransport.WriteAPIError(w, 400, "invalid_input", "請選擇同一資源由舊至新的兩個版本。")
		return
	}
	if h.Read == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "版本查詢尚未設定。")
		return
	}
	read := func() (change.Diff, error) { return h.Read(r.Context(), actor, kind, repo, id, [2]int64{from, to}) }
	diff, err := read()
	if errors.Is(err, change.ErrNotFound) || errors.Is(err, repository.ErrNotFound) {
		httptransport.WriteAPIError(w, 404, "not_found", "找不到可比較的版本。")
		return
	}
	if err != nil {
		httptransport.WriteResourceError(w, 503, "unavailable", "版本查詢暫時無法使用。", err, true)
		return
	}
	result := publicapi.ResourceChange{FromVersion: from, ToVersion: to, FromAt: diff.FromAt, ToAt: diff.ToAt, FromAuthor: (*publicapi.PublicAttribution)(diff.FromAuthor), ToAuthor: (*publicapi.PublicAttribution)(diff.ToAuthor)}
	result.ResourceRef.RepositoryId = repo
	result.ResourceRef.Kind = kind
	result.ResourceRef.Id = id
	result.Fields = make([]struct {
		After  string `json:"after"`
		Before string `json:"before"`
		Field  string `json:"field"`
	}, len(diff.Fields))
	for i, f := range diff.Fields {
		result.Fields[i].Field = f.Field
		result.Fields[i].Before = f.Before
		result.Fields[i].After = f.After
	}
	guarded := httptransport.GuardReadDelivery(w, actor, func() (string, string, bool) { return httptransport.AuthenticatePublicRead(h.Auth, w, r) }, func() (bool, error) {
		current, err := read()
		if errors.Is(err, change.ErrNotFound) || errors.Is(err, repository.ErrNotFound) {
			return false, nil
		}
		return reflect.DeepEqual(current, diff), err
	})
	httptransport.WriteJSON(guarded, http.StatusOK, result)
}
