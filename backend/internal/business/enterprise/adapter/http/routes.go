package enterprisehttp

import (
	"context"
	organization "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/command"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/query"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated"
)

type Handler struct {
	Governance command.MembershipStore
	Store      port.Store
	Auth       orghttp.Authenticator
}

func (h Handler) CreateEnterprise(w http.ResponseWriter, r *http.Request) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input generated.CreateOrganizationRequest
		if err := orghttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return enterpriseLinkResponse(command.Create(ctx, h.Store, user, input.Name))
	})
}

func (h Handler) GetEnterprise(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		return enterpriseResponse(query.Detail(ctx, h.Store, user, enterpriseId))
	})
}

func (h Handler) AddEnterpriseOwner(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input generated.EnterpriseOwnerRequest
		if err := orghttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return enterpriseLinkResponse(command.AddOwner(ctx, h.Store, user, enterpriseId, input.UserId))
	})
}

func (h Handler) AttachEnterpriseOrganization(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input generated.SelectOrganizationRequest
		if err := orghttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return enterpriseLinkResponse(command.AttachOrganization(ctx, h.Store, user, enterpriseId, input.OrganizationId))
	})
}

func (h Handler) SetEnterpriseMemberRole(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	orghttp.Serve(w, r, h.Auth, h.Governance != nil, func(ctx context.Context, user string) (any, error) {
		var input struct {
			UserId          string `json:"userId"`
			Role            string `json:"role"`
			RequestId       string `json:"requestId"`
			ExpectedVersion *int64 `json:"expectedVersion"`
		}
		if err := orghttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		if input.ExpectedVersion == nil {
			return nil, organization.ErrInvalid
		}
		change := command.MemberChange{EnterpriseID: enterpriseId, Actor: user, Target: input.UserId, Role: string(input.Role), ExpectedVersion: *input.ExpectedVersion, RequestID: input.RequestId}
		if err := h.Governance.SetMemberRole(ctx, change); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

func (h Handler) GetEnterpriseMembershipState(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		detail, err := query.Detail(ctx, h.Store, user, enterpriseId)
		if err != nil {
			return nil, err
		}
		if detail == nil || detail.MembershipVersion == nil {
			return nil, organization.ErrNotFound
		}
		return generated.EnterpriseMembershipState{Version: *detail.MembershipVersion}, nil
	})
}
