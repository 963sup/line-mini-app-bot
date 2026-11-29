package teamhttp

import (
	"context"
	"errors"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/http"
	organizationmodel "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	teamapp "github.com/963sup/line-mini-app-bot/internal/business/team/application"
	teamApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/team/application/dto"
	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/domain"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated"
)

type Store interface {
	teamapp.ActivationStore
	teamapp.BindingStore
	teamapp.AssignmentStore
	List(ctx context.Context, user string, organizationId string) (*teamApplicationDto.Listing, error)
}

type Handler struct {
	VerifyGroupMember teamapp.MembershipCheck
	Store             Store
	Auth              orghttp.Authenticator
}

func (h Handler) SetTeamManagement(w http.ResponseWriter, r *http.Request, teamId string) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input generated.TeamManagement
		if err := orghttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		groupID := ""
		if input.GroupId != nil {
			groupID = *input.GroupId
		}
		err := teamapp.Activate(ctx, h.Store, h.VerifyGroupMember, teamdomain.Activation{Actor: user, TeamID: teamId, GroupID: groupID, Scope: string(input.ManagementScope), ManagementID: input.ManagementId, Maintainer: input.InitialMaintainerUserId})
		switch {
		case errors.Is(err, teamdomain.ErrActivationDenied):
			return nil, organizationmodel.ErrNotFound
		case errors.Is(err, teamdomain.ErrActivationConflict):
			return nil, organizationmodel.ErrConflict
		default:
			return nil, err
		}
	})
}

func (h Handler) SetTeamLineBinding(w http.ResponseWriter, r *http.Request, teamId string) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		var input struct {
			GroupID   string `json:"groupId"`
			RequestID string `json:"requestId"`
			Linked    *bool  `json:"linked"`
		}
		if err := orghttp.Decode(r, w, &input); err != nil {
			return nil, err
		}
		if input.Linked == nil {
			return nil, organizationmodel.ErrInvalid
		}
		cmd := teamdomain.LineBindingChange{TeamID: teamId, Actor: user, GroupID: input.GroupID, RequestID: input.RequestID, Linked: *input.Linked}
		err := teamapp.ChangeLineBinding(ctx, h.Store, h.VerifyGroupMember, cmd)
		if errors.Is(err, teamdomain.ErrActivationDenied) {
			return nil, organizationmodel.ErrNotFound
		}
		if errors.Is(err, teamdomain.ErrActivationConflict) {
			return nil, organizationmodel.ErrConflict
		}
		return nil, err
	})
}

func (h Handler) AssignEnterpriseTeam(w http.ResponseWriter, r *http.Request, organizationId, teamId string) {
	h.changeAssignment(w, r, organizationId, teamId, true)
}

func (h Handler) RemoveEnterpriseTeam(w http.ResponseWriter, r *http.Request, organizationId, teamId string) {
	h.changeAssignment(w, r, organizationId, teamId, false)
}

func (h Handler) changeAssignment(w http.ResponseWriter, r *http.Request, organizationID, teamID string, assigned bool) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		err := teamapp.AssignEnterpriseTeam(ctx, h.Store, user, organizationID, teamID, assigned)
		if errors.Is(err, teamapp.ErrAssignmentNotFound) {
			return nil, organizationmodel.ErrNotFound
		}
		return nil, err
	})
}

func (h Handler) ListOrganizationTeams(w http.ResponseWriter, r *http.Request, organizationId string) {
	orghttp.Serve(w, r, h.Auth, h.Store != nil, func(ctx context.Context, user string) (any, error) {
		return teamResponse(h.Store.List(ctx, user, organizationId))
	})
}
