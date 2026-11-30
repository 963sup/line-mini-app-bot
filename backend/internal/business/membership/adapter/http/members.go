// Package membershiphttp exposes Organization People through the existing Identity boundary.
package membershiphttp

import (
	"context"
	"errors"
	account "github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/domain"

	transport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated"
	"github.com/google/uuid"
)

type Handler struct {
	TeamRoster  func(context.Context, string, string) (application.TeamRoster, error)
	TeamMembers *application.TeamMembers
	Service     *application.Service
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
		transport.WriteAPIError(w, 503, "not_configured", "成員服務目前無法使用。")
		return
	}
	result, err := operation(r.Context(), actor)
	switch {
	case errors.Is(err, application.ErrOwnerMustTransfer):
		transport.WriteAPIError(w, 409, "owner_must_transfer", "請先移轉組織所有權。")
	case errors.Is(err, domain.ErrInvalidQualification):
		transport.WriteAPIError(w, 400, "invalid_input", "請確認成員、角色及資格版本。")
	case errors.Is(err, domain.ErrQualificationConflict), errors.Is(err, application.ErrDepartureConflict):
		transport.WriteAPIError(w, 409, "conflict", "操作已變更，請重新整理後再試。")
	case errors.Is(err, application.ErrForbidden):
		transport.WriteAPIError(w, 404, "not_found", "找不到組織或成員，或你已無操作權限。")
	case err != nil:
		transport.WriteServiceError(w, 503, "unavailable", "暫時無法完成操作。", err)
	case result == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		transport.WriteJSON(w, http.StatusOK, result)
	}
}

func (h Handler) ListOrganizationMembers(w http.ResponseWriter, r *http.Request, organizationID string) {
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		roster, err := h.Service.ListMembers(ctx, actor, organizationID)
		if err != nil {
			return nil, err
		}
		result := generated.OrganizationMembers{
			AuditHistoryStatus: generated.AuditHistoryStatusUnavailable,
			OrganizationName:   roster.Name, CanLeave: roster.CanLeave, CanRemove: roster.CanRemove, IsOwner: roster.IsOwner, CanTransferOwnership: roster.CanTransferOwnership,
			Members: make([]generated.OrganizationMember, 0, len(roster.People)),
		}
		for _, person := range roster.People {
			result.Members = append(result.Members, generated.OrganizationMember{MemberId: person.ID, Owner: person.Owner, Self: person.Self, CanRemove: person.CanRemove, CanReceiveOwnership: person.CanReceiveOwnership})
		}
		return result, nil
	})
}

func (h Handler) LeaveOrganization(w http.ResponseWriter, r *http.Request, organizationID string, params generated.LeaveOrganizationParams) {
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		return nil, h.Service.EndMembership(ctx, actor, organizationID, "", params.IdempotencyKey)
	})
}

func (h Handler) RemoveOrganizationMember(w http.ResponseWriter, r *http.Request, organizationID, memberID string, params generated.RemoveOrganizationMemberParams) {
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		return nil, h.Service.EndMembership(ctx, actor, organizationID, memberID, params.IdempotencyKey)
	})
}

func (h Handler) SetTeamMember(w http.ResponseWriter, r *http.Request, teamId string, userId string) {
	h.serve(w, r, h.TeamMembers != nil, func(ctx context.Context, actor string) (any, error) {

		var input struct {
			Role            string `json:"role"`
			ExpectedVersion *int64 `json:"expectedVersion"`
			RequestID       string `json:"requestId"`
		}
		if err := governancehttp.Decode(r, w, &input); err != nil || !account.ValidUserID(userId) || input.ExpectedVersion == nil {
			return nil, domain.ErrInvalidQualification
		}
		id, err := uuid.Parse(input.RequestID)
		if err != nil || id == uuid.Nil || id.String() != input.RequestID {
			return nil, domain.ErrInvalidQualification
		}
		switch input.Role {
		case "removed":
			input.Role = ""
		case "member", "maintainer":
		default:
			return nil, domain.ErrInvalidQualification
		}
		return nil, h.TeamMembers.Change(ctx, application.TeamMemberChange{TeamID: teamId, TargetID: userId, ActorID: actor, Role: input.Role, ExpectedVersion: *input.ExpectedVersion, RequestID: input.RequestID})
	})
}

func (h Handler) ListTeamMembers(w http.ResponseWriter, r *http.Request, teamId string) {
	h.serve(w, r, h.TeamRoster != nil, func(ctx context.Context, actor string) (any, error) {
		roster, err := h.TeamRoster(ctx, teamId, actor)
		if err != nil {
			return nil, err
		}
		members := make([]generated.TeamMember, 0, len(roster.Members))
		for _, m := range roster.Members {
			var userID *string
			if m.UserID != "" {
				userID = &m.UserID
			}
			members = append(members, generated.TeamMember{MemberId: m.MemberID, UserId: userID, Role: m.Role, Active: m.Active, Version: m.Version})
		}
		return generated.TeamRoster{CanManageMembers: roster.CanManageMembers, Members: members, CanManageMaintainers: roster.CanManageMaintainers}, nil
	})
}
