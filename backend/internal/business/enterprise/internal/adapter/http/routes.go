package enterprisehttp

import (
	"context"
	"net/http"

	enterprisecontract "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/command"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/port"
	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Handler struct {
	ErrorResponses governancehttp.ErrorResponses
	Governance     command.MembershipStore
	Store          port.Store
	Auth           governancehttp.Authenticator
}

func (h Handler) CreateEnterprise(w http.ResponseWriter, r *http.Request) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input publicapi.CreateOrganizationRequest
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		return enterpriseLinkResponse(h.Store.CreateEnterprise(ctx, user, input.Name))
	})
}

func (h Handler) GetEnterprise(w http.ResponseWriter, r *http.Request, enterpriseID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		return enterpriseResponse(h.Store.Enterprise(ctx, user, enterpriseID))
	})
}

func (h Handler) GetEnterpriseOrganizationAffiliation(w http.ResponseWriter, r *http.Request, enterpriseID, organizationID string) {
	h.organizationAffiliation(w, r, enterpriseID, organizationID, false)
}
func (h Handler) SetEnterpriseOrganizationAffiliation(w http.ResponseWriter, r *http.Request, enterpriseID, organizationID string) {
	h.organizationAffiliation(w, r, enterpriseID, organizationID, true)
}
func (h Handler) organizationAffiliation(w http.ResponseWriter, r *http.Request, enterpriseID, organizationID string, write bool) {
	w.Header().Set("Cache-Control", "no-store")
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var change *enterprisecontract.AffiliationChange
		if write {
			var input publicapi.EnterpriseOrganizationAffiliationChange
			if err := governancehttp.Decode(r, w, &input); err != nil {
				return nil, err
			}
			if input.ExpectedRevision == nil || input.Attached == nil {
				return nil, enterprise.ErrInvalid
			}
			change = &enterprisecontract.AffiliationChange{Attached: *input.Attached, ExpectedRevision: *input.ExpectedRevision}
		}
		state, err := command.OrganizationAffiliation(ctx, h.Store, user, enterpriseID, organizationID, change)
		if err != nil {
			return nil, err
		}
		return publicapi.EnterpriseOrganizationAffiliation{Revision: state.Revision, Attached: state.Attached}, nil
	})
}

func (h Handler) SetEnterpriseMemberRole(w http.ResponseWriter, r *http.Request, enterpriseID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Governance != nil, func(ctx context.Context, user string) (any, error) {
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
			return nil, enterprise.ErrInvalid
		}
		change := command.MemberChange{EnterpriseID: enterpriseID, Actor: user, Target: input.UserId, Role: string(input.Role), ExpectedVersion: *input.ExpectedVersion, RequestID: input.RequestId}
		if err := h.Governance.SetMemberRole(ctx, change); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

func (h Handler) GetEnterpriseMembershipState(w http.ResponseWriter, r *http.Request, enterpriseID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		detail, err := h.Store.Enterprise(ctx, user, enterpriseID)
		if err != nil {
			return nil, err
		}
		if detail == nil || detail.MembershipVersion == nil {
			return nil, enterprise.ErrNotFound
		}
		return publicapi.EnterpriseMembershipState{Version: *detail.MembershipVersion}, nil
	})
}

func ErrorResponses() governancehttp.ErrorResponses {
	return append(governancehttp.ResourceErrors(enterprise.ErrInvalid, enterprise.ErrNotFound, enterprise.ErrConflict),
		governancehttp.ErrorResponse{Cause: enterprisecontract.ErrProvisioningForbidden, Status: 403, Code: "forbidden", Message: "帳號尚無企業開通資格。"},
		governancehttp.ErrorResponse{Cause: enterprise.ErrLastOwner, Status: 409, Code: "conflict", Message: "企業須保留至少一位有效 Owner。"},
		governancehttp.ErrorResponse{Cause: enterprise.ErrMembershipConflict, Status: 409, Code: "conflict", Message: "資格版本或操作內容已變更，請重新讀取企業。"},
	)
}
