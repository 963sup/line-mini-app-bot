package journalhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	types "github.com/oapi-codegen/runtime/types"

	journaldto "github.com/963sup/line-mini-app-bot/internal/business/journal/application/dto"
	journalport "github.com/963sup/line-mini-app-bot/internal/business/journal/application/port"
	journalentity "github.com/963sup/line-mini-app-bot/internal/business/journal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/getkin/kin-openapi/openapi3filter"
	middleware "github.com/oapi-codegen/nethttp-middleware"
)

type (
	Authenticator interface {
		Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
	}
	journalServer struct{ service journalport.Operations }
)

var _ httpapi.JournalServer = (*journalServer)(nil)

func Register(mux *http.ServeMux, service journalport.Operations, auth Authenticator) {
	spec, err := httpapi.Spec()
	if err != nil {
		panic(err)
	}
	httpapi.RegisterJournals(mux, &journalServer{service}, func(next http.Handler) http.Handler {
		document := *spec
		validate := middleware.OapiRequestValidatorWithOptions(&document, &middleware.Options{
			DoNotValidateServers: true,
			Options: openapi3filter.Options{AuthenticationFunc: func(ctx context.Context, _ *openapi3filter.AuthenticationInput) error {
				if _, ok := authentication.FromContext(ctx); !ok {
					return errors.New("unverified identity")
				}
				return nil
			}},
			ErrorHandlerWithOpts: func(_ context.Context, _ error, w http.ResponseWriter, _ *http.Request, _ middleware.ErrorHandlerOpts) {
				httptransport.WriteAPIError(w, 400, "invalid_input", "請求資料不符合日誌契約。")
			},
		})(next)
		return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			user, name, ok := auth.Authenticate(w, r)
			if !ok {
				return
			}
			if r.Method == http.MethodHead {
				r = r.Clone(r.Context())
				r.Method = http.MethodGet
			}
			for _, values := range r.URL.Query() {
				if len(values) > 1 {
					httptransport.WriteAPIError(w, 400, "invalid_input", "請勿重複查詢參數。")
					return
				}
			}
			if r.Method == http.MethodPost || r.Method == http.MethodPatch {
				media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || media != "application/json" {
					httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 65536)
				if r.Method == http.MethodPost && len(r.Header.Values("Idempotency-Key")) != 1 {
					httptransport.WriteAPIError(w, 400, "invalid_input", "請提供唯一的重試識別碼。")
					return
				}
			}
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			validate.ServeHTTP(w, r.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: user, Name: name})))
		}))
	})
}

func writeError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, journalentity.ErrInput):
		httptransport.WriteResourceError(w, 400, "invalid_input", "日誌資料無效。", err, false)
	case errors.Is(err, journalentity.ErrNotFound):
		httptransport.WriteResourceError(w, 404, "not_found", "找不到日誌或關聯來源。", err, false)
	case errors.Is(err, journalentity.ErrConflict):
		httptransport.WriteResourceError(w, 409, "idempotency_conflict", "重試識別碼已用於不同內容。", err, false)
	default:
		httptransport.WriteResourceError(w, 503, "unavailable", "日誌服務暫時無法使用。", err, true)
	}
	return true
}

func (s *journalServer) enabled(w http.ResponseWriter) bool {
	if s.service != nil {
		return true
	}
	httptransport.WriteAPIError(w, 503, "not_configured", "群組日誌尚未啟用。")
	return false
}

func source(r *publicapi.JournalReference) *journalentity.Reference {
	if r == nil {
		return nil
	}
	return &journalentity.Reference{Kind: string(r.Type), ID: r.Id}
}

func refView(r *journalentity.Reference) *publicapi.JournalReference {
	if r == nil {
		return nil
	}
	return &publicapi.JournalReference{Type: publicapi.JournalReferenceType(r.Kind), Id: r.ID}
}
func names(values []string) []string { return append([]string{}, values...) }
func view(e journalentity.Entry) publicapi.Journal {
	j := publicapi.Journal{Id: e.ID, CreatorId: e.CreatorID, CreatedAt: e.CreatedAt, GroupId: e.GroupID, RepositoryId: e.RepositoryID, WorkDate: types.Date{Time: e.WorkDate}, Personnel: publicapi.JournalPersonnel{Management: names(e.Personnel.Management), Control: names(e.Personnel.Control), Workers: names(e.Personnel.Workers)}, TodayItems: []publicapi.JournalTodayItem{}, TomorrowItems: []publicapi.JournalTomorrowItem{}}
	for _, i := range e.Today {
		j.TodayItems = append(j.TodayItems, publicapi.JournalTodayItem{Name: i.Name, CompletionPercent: i.Percent, Reference: refView(i.Reference), ObjectId: i.ObjectID, SpaceIds: i.SpaceIDs, ObjectName: i.ObjectName, SpaceNames: i.SpaceNames})
	}
	for _, i := range e.Tomorrow {
		j.TomorrowItems = append(j.TomorrowItems, publicapi.JournalTomorrowItem{Name: i.Name, ExpectedCompletionPercent: i.Percent, Reference: refView(i.Reference), ObjectId: i.ObjectID, SpaceIds: i.SpaceIDs, ObjectName: i.ObjectName, SpaceNames: i.SpaceNames})
	}
	return j
}

func (s *journalServer) CreateJournal(w http.ResponseWriter, r *http.Request, p publicapi.CreateJournalParams) {
	var b publicapi.JournalCreation
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&b) != nil || decoder.Decode(new(any)) != io.EOF || b.RepositoryId == "" || len(b.TodayItems)+len(b.TomorrowItems) == 0 {
		writeError(w, journalentity.ErrInput)
		return
	}
	if !s.enabled(w) {
		return
	}
	d := journalentity.Draft{RepositoryID: b.RepositoryId, WorkDate: b.WorkDate.Time, Personnel: journalentity.Personnel{Control: b.Personnel.Control, Management: b.Personnel.Management, Workers: b.Personnel.Workers}}
	for _, i := range b.TodayItems {
		d.Today = append(d.Today, journalentity.Work{Name: i.Name, Percent: i.CompletionPercent, Reference: source(i.Reference), ObjectID: i.ObjectId, SpaceIDs: i.SpaceIds})
	}
	for _, i := range b.TomorrowItems {
		d.Tomorrow = append(d.Tomorrow, journalentity.Work{Name: i.Name, Percent: i.ExpectedCompletionPercent, Reference: source(i.Reference), ObjectID: i.ObjectId, SpaceIDs: i.SpaceIds})
	}
	e, err := s.service.Create(r.Context(), authentication.UserID(r.Context()), p.IdempotencyKey, d)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 201, view(e))
	}
}

func (s *journalServer) GetJournal(w http.ResponseWriter, r *http.Request, id string) {
	if !s.enabled(w) {
		return
	}
	e, err := s.service.Get(r.Context(), authentication.UserID(r.Context()), id)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, view(e))
	}
}

func (s *journalServer) ListJournals(w http.ResponseWriter, r *http.Request, p publicapi.ListJournalsParams) {
	if !s.enabled(w) {
		return
	}
	var f journaldto.Filter
	if p.RepositoryId != nil {
		f.RepositoryID = *p.RepositoryId
	}
	if p.GroupId != nil {
		f.GroupID = *p.GroupId
	}
	if p.WorkDate != nil {
		f.WorkDate = p.WorkDate.String()
	}
	if p.Cursor != nil {
		f.Cursor = *p.Cursor
	}
	page, err := s.service.List(r.Context(), authentication.UserID(r.Context()), f)
	if writeError(w, err) {
		return
	}
	items := make([]publicapi.Journal, 0, len(page.Items))
	for _, e := range page.Items {
		journal := view(e)
		if p.IncludeProgress != nil && *p.IncludeProgress {
			rows := make([]publicapi.JournalProgress, 0, len(e.Today)+len(e.Tomorrow))
			for _, item := range e.Today {
				rows = append(rows, publicapi.JournalProgress{Name: item.Name, Today: &item.Percent})
			}
			for _, item := range e.Tomorrow {
				rows = append(rows, publicapi.JournalProgress{Name: item.Name, Tomorrow: &item.Percent})
			}
			journal.Progress = &rows
		}
		items = append(items, journal)
	}
	httptransport.WriteJSON(w, 200, publicapi.JournalPage{Items: items, NextCursor: page.NextCursor})
}
