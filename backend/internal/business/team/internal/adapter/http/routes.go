package teamhttp

import (
	"context"
	"errors"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"

	teamapp "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application"
	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/dto"
	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Store interface {
	CreateOrganizationTeam(ctx context.Context, actor, organizationID, requestID, name, maintainer string) (string, error)
	teamapp.ActivationStore
	teamapp.BindingStore
	GroupTeam(context.Context, string, string) (*teamdto.LinkedTeam, error)
	GetLineBinding(context.Context, string, string) (*string, error)
	SetParent(context.Context, string, string, string) error
	Ancestors(context.Context, string, string) ([]string, error)
	teamapp.AssignmentStore
	List(ctx context.Context, user string, organizationId string) (*teamdto.Listing, error)
}

type Handler struct {
	ErrorResponses    governancehttp.ErrorResponses
	VerifyGroupMember teamapp.MembershipCheck
	Store             Store
	Auth              governancehttp.Authenticator
}

func ErrorResponses() governancehttp.ErrorResponses {
	return governancehttp.ResourceErrors(teamdomain.ErrInvalid, teamdomain.ErrNotFound, teamdomain.ErrConflict)
}

func (h Handler) SetTeamParent(w http.ResponseWriter, r *http.Request, teamID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, actor string) (any, error) {
		var input publicapi.TeamParentChange
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		if input.ParentTeamId == "" {
			return nil, teamdomain.ErrInvalid
		}
		return nil, h.Store.SetParent(ctx, actor, teamID, input.ParentTeamId)
	})
}

func (h Handler) RemoveTeamParent(w http.ResponseWriter, r *http.Request, teamID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, actor string) (any, error) {
		return nil, h.Store.SetParent(ctx, actor, teamID, "")
	})
}

func (h Handler) ListTeamAncestors(w http.ResponseWriter, r *http.Request, teamID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, actor string) (any, error) {
		ids, err := h.Store.Ancestors(ctx, actor, teamID)
		return publicapi.TeamAncestors{TeamIds: ids}, err
	})
}

func (h Handler) CreateOrganizationTeam(w http.ResponseWriter, r *http.Request, organizationID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, actor string) (any, error) {
		var input publicapi.OrganizationTeamCreation
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		id, err := h.Store.CreateOrganizationTeam(ctx, actor, organizationID, input.RequestId, input.Name, input.InitialMaintainerUserId)
		if errors.Is(err, teamdomain.ErrActivationDenied) {
			return nil, teamdomain.ErrNotFound
		}
		if errors.Is(err, teamdomain.ErrActivationConflict) {
			return nil, teamdomain.ErrConflict
		}
		return publicapi.CreatedTeam{TeamId: id}, err
	})
}

func (h Handler) SetTeamManagement(w http.ResponseWriter, r *http.Request, teamID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input publicapi.TeamManagement
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		if input.ManagementScope != "enterprise" {
			return nil, teamdomain.ErrInvalid
		}
		groupID := ""
		if input.GroupId != nil {
			groupID = *input.GroupId
		}
		err := teamapp.Activate(ctx, h.Store, h.VerifyGroupMember, teamdomain.Activation{Actor: user, TeamID: teamID, GroupID: groupID, Scope: string(input.ManagementScope), ManagementID: input.ManagementId, Maintainer: input.InitialMaintainerUserId})
		switch {
		case errors.Is(err, teamdomain.ErrActivationDenied):
			return nil, teamdomain.ErrNotFound
		case errors.Is(err, teamdomain.ErrActivationConflict):
			return nil, teamdomain.ErrConflict
		default:
			return nil, err
		}
	})
}

func (h Handler) SetTeamLineBinding(w http.ResponseWriter, r *http.Request, teamID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input struct {
			GroupID   string `json:"groupId"`
			RequestID string `json:"requestId"`
			Linked    *bool  `json:"linked"`
		}
		if err := governancehttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		if input.Linked == nil {
			return nil, teamdomain.ErrInvalid
		}
		cmd := teamdomain.LineBindingChange{TeamID: teamID, Actor: user, GroupID: input.GroupID, RequestID: input.RequestID, Linked: *input.Linked}
		err := teamapp.ChangeLineBinding(ctx, h.Store, h.VerifyGroupMember, cmd)
		if errors.Is(err, teamdomain.ErrActivationDenied) {
			return nil, teamdomain.ErrNotFound
		}
		if errors.Is(err, teamdomain.ErrActivationConflict) {
			return nil, teamdomain.ErrConflict
		}
		return nil, err
	})
}

func (h Handler) AssignEnterpriseTeam(w http.ResponseWriter, r *http.Request, organizationID, teamID string) {
	h.changeAssignment(w, r, organizationID, teamID, true)
}

func (h Handler) RemoveEnterpriseTeam(w http.ResponseWriter, r *http.Request, organizationID, teamID string) {
	h.changeAssignment(w, r, organizationID, teamID, false)
}

func (h Handler) changeAssignment(w http.ResponseWriter, r *http.Request, organizationID, teamID string, assigned bool) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		err := teamapp.AssignEnterpriseTeam(ctx, h.Store, user, organizationID, teamID, assigned)
		if errors.Is(err, teamapp.ErrAssignmentNotFound) {
			return nil, teamdomain.ErrNotFound
		}
		return nil, err
	})
}

func (h Handler) ListOrganizationTeams(w http.ResponseWriter, r *http.Request, organizationID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		return teamResponse(h.Store.List(ctx, user, organizationID))
	})
}

func (h Handler) GetTeamLineBinding(w http.ResponseWriter, r *http.Request, teamID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		group, err := h.Store.GetLineBinding(ctx, user, teamID)
		if errors.Is(err, teamdomain.ErrActivationDenied) {
			return nil, teamdomain.ErrNotFound
		}
		return map[string]any{"groupId": group}, err
	})
}

func (h Handler) GetGroupTeam(w http.ResponseWriter, r *http.Request, groupID string) {
	h.ErrorResponses.Serve(w, r, h.Auth, h.Store != nil && h.VerifyGroupMember != nil, func(ctx context.Context, user string) (any, error) {
		if !lineid.ValidGroup(groupID) {
			return nil, teamdomain.ErrInvalid
		}
		member, err := h.VerifyGroupMember(ctx, groupID, user)
		if err != nil {
			return nil, err
		}
		if !member {
			return nil, teamdomain.ErrNotFound
		}
		team, err := h.Store.GroupTeam(ctx, user, groupID)
		if err != nil {
			return nil, err
		}
		return map[string]string{"teamId": team.TeamID, "name": team.Name, "managementScope": team.ManagementScope, "managementId": team.ManagementID}, nil
	})
}
