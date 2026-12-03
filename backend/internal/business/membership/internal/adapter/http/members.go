// Package membershiphttp exposes Organization People through the existing Identity boundary.
package membershiphttp

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/application"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"

	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/google/uuid"
)

type Handler struct {
	TeamRoster  func(context.Context, string, string) (membershipapp.TeamRoster, error)
	TeamMembers *membershipapp.TeamMembers
	Service     *membershipapp.Service
	Auth        interface {
		Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
	}
}

func (h Handler) serve(w http.ResponseWriter, r *http.Request, ready bool, operation func(context.Context, string) (any, error)) {
	actor, _, authenticated := h.Auth.Authenticate(w, r)
	if !authenticated {
		return
	}
	if !ready {
		httptransport.WriteAPIError(w, 503, "not_configured", "成員服務目前無法使用。")
		return
	}
	result, err := operation(r.Context(), actor)
	switch {
	case errors.Is(err, membershipapp.ErrLastActiveOwner):
		httptransport.WriteAPIError(w, 409, "last_active_owner", "請至少保留一位有效擁有者。")
	case errors.Is(err, membershipdomain.ErrInvalidQualification):
		httptransport.WriteAPIError(w, 400, "invalid_input", "請確認成員、角色及資格版本。")
	case errors.Is(err, membershipdomain.ErrQualificationConflict), errors.Is(err, membershipapp.ErrDepartureConflict):
		httptransport.WriteAPIError(w, 409, "conflict", "操作已變更，請重新整理後再試。")
	case errors.Is(err, membershipapp.ErrPendingInvitation):
		httptransport.WriteAPIError(w, 409, "invitation_pending", "已有待處理的邀請。")
	case errors.Is(err, membershipapp.ErrAlreadyMember):
		httptransport.WriteAPIError(w, 409, "already_member", "對方已是組織成員。")
	case errors.Is(err, membership.ErrForbidden), errors.Is(err, membershipapp.ErrUnavailableInvitation):
		httptransport.WriteAPIError(w, 404, "not_found", "找不到組織或成員，或你已無操作權限。")
	case err != nil:
		httptransport.WriteServiceError(w, 503, "unavailable", "暫時無法完成操作。", err)
	case result == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		governancehttp.WriteResult(w, r, h.Auth, actor, result, operation, func(err error) bool {
			return errors.Is(err, membership.ErrForbidden) || errors.Is(err, membershipapp.ErrUnavailableInvitation)
		})
	}
}

func (h Handler) ListOrganizationMembers(w http.ResponseWriter, r *http.Request, organizationID string) {
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		roster, err := h.Service.ListMembers(ctx, actor, organizationID)
		if err != nil {
			return nil, err
		}
		result := publicapi.OrganizationMembers{
			AuditHistoryStatus: publicapi.ScopeAuditHistoryStatusUnavailable,
			OrganizationName:   roster.Name, CanLeave: roster.CanLeave, CanRemove: roster.CanRemove, IsOwner: roster.IsOwner,
			Members: make([]publicapi.OrganizationMember, 0, len(roster.People)),
		}
		if roster.IsOwner {
			result.AuditHistoryStatus = publicapi.ScopeAuditHistoryStatusAvailable
		}
		for _, person := range roster.People {
			result.Members = append(result.Members, publicapi.OrganizationMember{MemberId: person.ID, Owner: person.Owner, Self: person.Self, CanRemove: person.CanRemove})
		}
		return result, nil
	})
}

func (h Handler) LeaveOrganization(w http.ResponseWriter, r *http.Request, organizationID string, params publicapi.LeaveOrganizationParams) {
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		return nil, h.Service.EndMembership(ctx, actor, organizationID, "", params.IdempotencyKey)
	})
}

func (h Handler) RemoveOrganizationMember(w http.ResponseWriter, r *http.Request, organizationID, memberID string, params publicapi.RemoveOrganizationMemberParams) {
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		return nil, h.Service.EndMembership(ctx, actor, organizationID, memberID, params.IdempotencyKey)
	})
}

func (h Handler) SetTeamMember(w http.ResponseWriter, r *http.Request, teamID string, userID string) {
	h.serve(w, r, h.TeamMembers != nil, func(ctx context.Context, actor string) (any, error) {
		var input struct {
			Role            string `json:"role"`
			ExpectedVersion *int64 `json:"expectedVersion"`
			RequestID       string `json:"requestId"`
		}
		if err := governancehttp.Decode(r, w, &input); err != nil || !identity.ValidUserID(userID) || input.ExpectedVersion == nil {
			return nil, membershipdomain.ErrInvalidQualification
		}
		id, err := uuid.Parse(input.RequestID)
		if err != nil || id == uuid.Nil || id.String() != input.RequestID {
			return nil, membershipdomain.ErrInvalidQualification
		}
		switch input.Role {
		case "removed":
			input.Role = ""
		case "member", "maintainer":
		default:
			return nil, membershipdomain.ErrInvalidQualification
		}
		return nil, h.TeamMembers.Change(ctx, membershipapp.TeamMemberChange{TeamID: teamID, TargetID: userID, ActorID: actor, Role: input.Role, ExpectedVersion: *input.ExpectedVersion, RequestID: input.RequestID})
	})
}

func (h Handler) ListTeamMembers(w http.ResponseWriter, r *http.Request, teamID string) {
	h.serve(w, r, h.TeamRoster != nil, func(ctx context.Context, actor string) (any, error) {
		roster, err := h.TeamRoster(ctx, teamID, actor)
		if err != nil {
			return nil, err
		}
		members := make([]publicapi.TeamMember, 0, len(roster.Members))
		for _, m := range roster.Members {
			var userID *string
			if m.UserID != "" {
				userID = &m.UserID
			}
			members = append(members, publicapi.TeamMember{MemberId: m.MemberID, UserId: userID, Role: m.Role, Active: m.Active, Version: m.Version})
		}
		return publicapi.TeamRoster{CanManageMembers: roster.CanManageMembers, Members: members, CanManageMaintainers: roster.CanManageMaintainers}, nil
	})
}
