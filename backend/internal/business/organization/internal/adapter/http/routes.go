package organizationhttp

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	organizationdto "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/application/dto"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/domain/entity"
)

import (
	"context"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"

	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Store interface {
	Context(ctx context.Context, user string, preference string, write bool) (*organizationdto.Context, error)
	Create(ctx context.Context, user, name, requestID string) (*organizationentity.Organization, error)
	GetBasePermission(ctx context.Context, id, actor string) (*organizationdto.BasePermission, error)
	SetBasePermission(ctx context.Context, id, actor string, role auth.RepositoryRole, version int64) (*organizationdto.BasePermission, error)
	GetOwners(ctx context.Context, id string, actor string) (*organizationdto.OwnerGovernance, error)
	SetOwner(ctx context.Context, id string, actor string, memberRef string, revision int64, promote bool) error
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
		return organizationResponse(h.Store.Create(ctx, user, input.Name, input.RequestId))
	})
}

func ErrorResponses() governancehttp.ErrorResponses {
	return governancehttp.ResourceErrors(organization.ErrInvalid, organization.ErrNotFound, organization.ErrConflict)
}

func (h Handler) GetOrganizationBasePermission(w http.ResponseWriter, r *http.Request, organizationID string) {
	w.Header().Set("Cache-Control", "no-store")
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, actor string) (any, error) {
		return basePermissionResponse(h.Store.GetBasePermission(ctx, organizationID, actor))
	})
}

func (h Handler) SetOrganizationBasePermission(w http.ResponseWriter, r *http.Request, organizationID string) {
	w.Header().Set("Cache-Control", "no-store")
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, actor string) (any, error) {
		var input publicapi.OrganizationBasePermissionUpdate
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return basePermissionResponse(h.Store.SetBasePermission(ctx, organizationID, actor, auth.RepositoryRole(input.Role), input.ExpectedVersion))
	})
}

func basePermissionResponse(state *organizationdto.BasePermission, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return publicapi.OrganizationBasePermission{Role: publicapi.OrganizationBaseRole(state.Role), Version: state.Version}, nil
}

func (h Handler) GetOrganizationOwners(w http.ResponseWriter, r *http.Request, organizationID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, actor string) (any, error) {
		current, err := h.Store.GetOwners(ctx, organizationID, actor)
		if err != nil {
			return nil, err
		}
		response := publicapi.OrganizationOwners{Revision: current.Revision, Owners: make([]string, 0, len(current.Owners))}
		for _, owner := range current.Owners {
			response.Owners = append(response.Owners, membership.MemberRef(organizationID, owner))
		}
		return response, nil
	})
}

func (h Handler) PromoteOrganizationOwner(w http.ResponseWriter, r *http.Request, organizationID string, memberID string, params publicapi.PromoteOrganizationOwnerParams) {
	h.setOwner(w, r, organizationID, memberID, params.ExpectedRevision, true)
}

func (h Handler) DemoteOrganizationOwner(w http.ResponseWriter, r *http.Request, organizationID string, memberID string, params publicapi.DemoteOrganizationOwnerParams) {
	h.setOwner(w, r, organizationID, memberID, params.ExpectedRevision, false)
}

func (h Handler) setOwner(w http.ResponseWriter, r *http.Request, organizationID string, memberID string, revision int64, promote bool) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, actor string) (any, error) {
		if len(memberID) != 64 || revision < 1 || len(r.URL.Query()["expectedRevision"]) != 1 {
			return nil, organization.ErrInvalid
		}
		return nil, h.Store.SetOwner(ctx, organizationID, actor, memberID, revision, promote)
	})
}
