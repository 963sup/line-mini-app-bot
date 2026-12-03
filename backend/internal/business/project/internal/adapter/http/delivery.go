package projecthttp

import (
	"context"
	"errors"
	"net/http"
	"reflect"

	project "github.com/963sup/line-mini-app-bot/internal/business/project"
	entity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type disclosureKey struct{}
type projectDisclosure struct{ check func() (bool, error) }

func withDisclosure(ctx context.Context) (context.Context, func(context.Context) (bool, error)) {
	disclosure := &projectDisclosure{}
	return context.WithValue(ctx, disclosureKey{}, disclosure), func(context.Context) (bool, error) {
		if disclosure.check == nil {
			return false, nil
		}
		ok, err := disclosure.check()
		if errors.Is(err, project.ErrNotFound) || errors.Is(err, entity.ErrForbidden) {
			return false, nil
		}
		return ok, err
	}
}

func registerRead[T any](r *http.Request, initial T, read func() (T, error)) {
	if disclosure, ok := r.Context().Value(disclosureKey{}).(*projectDisclosure); ok {
		disclosure.check = func() (bool, error) {
			current, err := read()
			return err == nil && reflect.DeepEqual(initial, current), err
		}
	}
}

func readForDelivery[T any](r *http.Request, read func() (T, error)) (T, error) {
	initial, err := read()
	if err == nil {
		registerRead(r, initial, read)
	}
	return initial, err
}

func (s *projectServer) writeProject(w http.ResponseWriter, r *http.Request, kind, owner string, p entity.Project) {
	actor := authentication.UserID(r.Context())
	initial := view(p, actor)
	registerRead(r, initial, func() (publicapi.Project, error) {
		current, err := s.service.Get(r.Context(), actor, kind, owner, p.ID)
		return view(current, actor), err
	})
	httptransport.WriteJSON(w, http.StatusOK, initial)
}
