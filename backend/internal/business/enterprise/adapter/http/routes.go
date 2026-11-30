package enterprisehttp

import (
	"context"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/command"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated"
)

type Handler struct {
	Governance command.MembershipStore
	Store      port.Store
	Auth       governancehttp.Authenticator
}

func (h Handler) CreateEnterprise(w http.ResponseWriter, r *http.Request) {
	governancehttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input generated.CreateOrganizationRequest
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return enterpriseLinkResponse(h.Store.CreateEnterprise(ctx, user, input.Name))
	})
}

func (h Handler) GetEnterprise(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	governancehttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		return enterpriseResponse(h.Store.Enterprise(ctx, user, enterpriseId))
	})
}

func (h Handler) AttachEnterpriseOrganization(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	governancehttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input generated.SelectOrganizationRequest
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return enterpriseLinkResponse(command.AttachOrganization(ctx, h.Store, user, enterpriseId, input.OrganizationId))
	})
}

func (h Handler) SetEnterpriseMemberRole(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	governancehttp.Serve(w, r, h.Auth, h.Governance != nil, func(ctx context.Context, user string) (any, error) {
		var input struct {
			UserId          string `json:"userId"`
			Role            string `json:"role"`
			RequestId       string `json:"requestId"`
			ExpectedVersion *int64 `json:"expectedVersion"`
		}
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		if input.ExpectedVersion == nil {
			return nil, organizationentity.ErrInvalid
		}
		change := command.MemberChange{EnterpriseID: enterpriseId, Actor: user, Target: input.UserId, Role: string(input.Role), ExpectedVersion: *input.ExpectedVersion, RequestID: input.RequestId}
		if err := h.Governance.SetMemberRole(ctx, change); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

func (h Handler) GetEnterpriseMembershipState(w http.ResponseWriter, r *http.Request, enterpriseId string) {
	governancehttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		detail, err := h.Store.Enterprise(ctx, user, enterpriseId)
		if err != nil {
			return nil, err
		}
		if detail == nil || detail.MembershipVersion == nil {
			return nil, organizationentity.ErrNotFound
		}
		return generated.EnterpriseMembershipState{Version: *detail.MembershipVersion}, nil
	})
}
