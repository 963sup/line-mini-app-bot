package organizationhttp

import (
	organizationapp "github.com/963sup/line-mini-app-bot/internal/business/organization/application"
	organizationdto "github.com/963sup/line-mini-app-bot/internal/business/organization/application/dto"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
)

import (
	"context"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"

	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Store interface {
	Context(ctx context.Context, user string, preference string, write bool) (*organizationdto.Context, error)
	Create(ctx context.Context, user string, name string) (*organizationentity.Organization, error)
	organizationapp.OwnershipStore
}

type Handler struct {
	ErrorResponses governancehttp.ErrorResponses
	Store          Store
	Auth           governancehttp.Authenticator
}

func (h Handler) GetOrganizationContext(w http.ResponseWriter, r *http.Request) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		return contextResponse(h.Store.Context(ctx, user, "", false))
	})
}

func (h Handler) SelectOrganization(w http.ResponseWriter, r *http.Request) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input publicapi.SelectOrganizationRequest
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return contextResponse(h.Store.Context(ctx, user, input.OrganizationId, true))
	})
}

func (h Handler) CreateOrganization(w http.ResponseWriter, r *http.Request) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input publicapi.CreateOrganizationRequest
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return organizationResponse(h.Store.Create(ctx, user, input.Name))
	})
}

func (h Handler) TransferOrganization(w http.ResponseWriter, r *http.Request, organizationID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input publicapi.TransferOrganizationRequest
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		if len(input.MemberId) != 64 {
			return nil, organizationentity.ErrInvalid
		}
		_, err := organizationapp.TransferOwnership(ctx, h.Store, user, organizationID, input.MemberId)
		return nil, err
	})
}

func ErrorResponses() governancehttp.ErrorResponses {
	return governancehttp.ResourceErrors(organizationentity.ErrInvalid, organizationentity.ErrNotFound, organizationentity.ErrConflict)
}
