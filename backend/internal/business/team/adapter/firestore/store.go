package teamdb

import (
	"context"
	"errors"
	account "github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/firestore"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	organizationDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	teamapp "github.com/963sup/line-mini-app-bot/internal/business/team/application"
	teamApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/team/application/dto"
	groupport "github.com/963sup/line-mini-app-bot/internal/business/team/application/port"
	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/groupapproval"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func validTeamID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil && parsed.String() == id
}

type teamDocument struct {
	GroupID           string `firestore:"groupId"`
	InitialMaintainer string `firestore:"initialMaintainerUserId"`
	Status            string `firestore:"status"`
	Disabled          bool   `firestore:"disabled"`
	Name              string `firestore:"name"`
	Scope             string `firestore:"managementScope"`
	Manager           string `firestore:"managementId"`
}
type roomDocument struct {
	TeamID           string `firestore:"teamId"`
	LineDisconnected bool   `firestore:"lineDisconnected"`
	LineEventID      string `firestore:"lineEventId"`
	Name             string `firestore:"name"`
}
type parentDocument struct {
	Disabled   bool   `firestore:"disabled"`
	Enterprise string `firestore:"enterpriseId"`
}

type Store struct {
	EnterpriseRole       func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	OrganizationOwner    func(*firestore.Transaction, *firestore.DocumentRef, string) (string, error)
	DB                   *firestore.Client
	Channel              string
	OrganizationMember   func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	TeamMember           func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string) (bool, error)
	OpenMembership       func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string, string) error
	RequireParentManager func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
}

// IsTeamMember authorizes only an active team with formal membership.
func (s Store) IsTeamMember(ctx context.Context, teamID, actor string) (bool, error) {
	if !validTeamID(teamID) {
		return false, nil
	}
	if s.TeamMember == nil {
		return false, groupport.ErrUnavailable
	}
	result, err := orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*bool, error) {
		team, err := orgstore.Read[teamDocument](tx, root.Collection("teams").Doc(teamID))
		if status.Code(err) == codes.NotFound {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if team.Disabled || team.Status != "ACTIVE" {
			return nil, nil
		}
		ok, err := s.TeamMember(tx, root, teamID, team.Scope, team.Manager, actor)
		return &ok, err
	})
	return err == nil && result != nil && *result, err
}

func (s Store) managementAuthority(tx *firestore.Transaction, root *firestore.DocumentRef, kind, id, user string, doc parentDocument) (teamdomain.AssignmentAuthority, error) {
	a := teamdomain.AssignmentAuthority{Disabled: doc.Disabled}
	if doc.Disabled {
		return a, nil
	}
	if kind == "enterprise" && s.EnterpriseRole != nil {
		role, err := s.EnterpriseRole(tx, root, id, user)
		a.FormalRole = role
		return a, err
	}
	if kind == "organization" && s.OrganizationOwner != nil {
		owner, err := s.OrganizationOwner(tx, root, id)
		if user != "" && owner == user {
			a.FormalRole = "owner"
		}
		return a, err
	}
	return a, nil
}

// CommitActivation checks current Team and Membership facts on each transaction attempt.
func (s Store) CommitActivation(ctx context.Context, cmd teamdomain.Activation, verifiedGroupMember bool) error {
	if !validTeamID(cmd.TeamID) || cmd.GroupID != "" && !lineid.ValidGroup(cmd.GroupID) || len(cmd.ManagementID) != 36 || uuid.Validate(cmd.ManagementID) != nil || (cmd.Scope != "organization" && cmd.Scope != "enterprise") || !account.ValidUserID(cmd.Maintainer) {
		return organizationDomainEntity.ErrInvalid
	}
	if s.OpenMembership == nil || s.RequireParentManager == nil {
		return groupport.ErrUnavailable
	}
	_, err := orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*struct{}, error) {
		ref := root.Collection("teams").Doc(cmd.TeamID)
		team, err := orgstore.Read[teamDocument](tx, ref)
		unopened := status.Code(err) == codes.NotFound
		if !unopened && err != nil {
			return nil, err
		}
		state := teamdomain.ActivationState{Active: !team.Disabled && team.Status == "ACTIVE", Scope: team.Scope, ManagementID: team.Manager, InitialMaintainer: team.InitialMaintainer}
		var roomRef *firestore.DocumentRef
		var room roomDocument
		state.Active = state.Active || unopened
		var nomination *firestore.DocumentRef
		if unopened && cmd.GroupID != "" {
			roomRef = root.Collection("teamLineGroups").Doc(cmd.GroupID)
			room, err = orgstore.Read[roomDocument](tx, roomRef)
			if err != nil {
				return nil, err
			}
			if room.TeamID != "" {
				return nil, teamdomain.ErrActivationConflict
			}
			nomination = root.Collection("lineGroupSetupOperators").Doc(cmd.GroupID)
			grant, err := tx.Get(nomination)
			if status.Code(err) == codes.NotFound {
				return nil, teamdomain.ErrActivationDenied
			}
			if err != nil {
				return nil, err
			}
			if grant.Data()["userId"] != cmd.Actor {
				return nil, teamdomain.ErrActivationDenied
			}
			state.Disconnected = room.LineDisconnected || room.LineEventID == ""
		} else if !unopened && (team.Scope == "" || cmd.GroupID != "" && team.GroupID != cmd.GroupID) {
			return nil, teamdomain.ErrActivationConflict
		}
		replay, err := state.Check(cmd, verifiedGroupMember)
		if err != nil {
			return nil, err
		}
		if replay {
			err = s.RequireParentManager(tx, root, cmd.Scope, cmd.ManagementID, cmd.Actor)
		} else {
			err = s.OpenMembership(tx, root, cmd.TeamID, cmd.Scope, cmd.ManagementID, cmd.Actor, cmd.Maintainer)
		}
		if err != nil {
			if errors.Is(err, membershipapp.ErrForbidden) {
				return nil, organizationDomainEntity.ErrNotFound
			}
			return nil, err
		}
		if replay {
			return nil, nil
		}
		if roomRef != nil {
			if err := tx.Create(ref.Collection("lineBindingChanges").Doc("activation"), map[string]any{"actorUserId": cmd.Actor, "groupId": cmd.GroupID, "linked": true, "at": firestore.ServerTimestamp}); err != nil {
				return nil, err
			}
			if err := tx.Delete(nomination); err != nil {
				return nil, err
			}
			if err := tx.Update(roomRef, []firestore.Update{{Path: "teamId", Value: cmd.TeamID}}); err != nil {
				return nil, err
			}
		}
		return nil, tx.Create(ref, map[string]any{"managementScope": cmd.Scope, "managementId": cmd.ManagementID, "initialMaintainerUserId": cmd.Maintainer, "status": "ACTIVE", "groupId": cmd.GroupID, "name": room.Name})
	})
	if status.Code(err) == codes.AlreadyExists {
		return organizationDomainEntity.ErrConflict
	}
	return err
}

func (s Store) RunAssignment(ctx context.Context, organizationID, teamID string, apply func(teamapp.AssignmentWork) error) error {
	_, err := orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*struct{}, error) {
		if uuid.Validate(organizationID) != nil || !validTeamID(teamID) {
			return nil, organizationDomainEntity.ErrInvalid
		}
		return nil, apply(assignmentWork{store: s, tx: tx, root: root, organization: root.Collection("organizations").Doc(organizationID), teamID: teamID})
	})
	return err
}

type assignmentWork struct {
	store              Store
	tx                 *firestore.Transaction
	root, organization *firestore.DocumentRef
	teamID             string
}

func (w assignmentWork) Scope() (teamdomain.AssignmentScope, error) {
	org, err := orgstore.Read[parentDocument](w.tx, w.organization)
	if err != nil {
		return teamdomain.AssignmentScope{}, err
	}
	team, err := orgstore.Read[teamDocument](w.tx, w.root.Collection("teams").Doc(w.teamID))
	if err != nil {
		return teamdomain.AssignmentScope{}, err
	}
	return teamdomain.AssignmentScope{OrganizationActive: !org.Disabled, TeamActive: team.Status == "ACTIVE", TeamDisabled: team.Disabled, EnterpriseID: org.Enterprise, TeamScope: team.Scope, TeamManagerID: team.Manager}, nil
}

func (w assignmentWork) Authority(enterpriseID, actor string) (teamdomain.AssignmentAuthority, error) {
	ent, err := orgstore.Read[parentDocument](w.tx, w.root.Collection("enterprises").Doc(enterpriseID))
	if err != nil {
		return teamdomain.AssignmentAuthority{}, err
	}
	return w.store.managementAuthority(w.tx, w.root, "enterprise", enterpriseID, actor, ent)
}

func (w assignmentWork) Save(assigned bool) error {
	link := w.organization.Collection("enterpriseTeams").Doc(w.teamID)
	if assigned {
		return w.tx.Set(link, map[string]any{"teamId": w.teamID})
	}
	return w.tx.Delete(link)
}

func (s Store) List(ctx context.Context, user string, organizationId string) (*teamApplicationDto.Listing, error) {
	snapshot, err := orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*teamApplicationDto.Listing, error) {
		if uuid.Validate(organizationId) != nil {
			return nil, organizationDomainEntity.ErrInvalid
		}
		ref := root.Collection("organizations").Doc(organizationId)
		org, e := orgstore.Read[parentDocument](tx, ref)
		if e != nil {
			return nil, e
		}
		visible := false
		if !org.Disabled && s.OrganizationMember != nil {
			visible, e = s.OrganizationMember(tx, root, organizationId, user)
			if e != nil {
				return nil, e
			}
		}
		if !visible {
			return nil, organizationDomainEntity.ErrNotFound
		}
		teams := root.Collection("teams")
		local, e := tx.Documents(teams.Where("managementId", "==", organizationId)).GetAll()
		if e != nil {
			return nil, e
		}
		candidates := map[string]teamDocument{}
		for _, doc := range local {
			var team teamDocument
			if e := doc.DataTo(&team); e != nil {
				return nil, e
			}
			if team.Scope == "organization" {
				candidates[doc.Ref.ID] = team
			}
		}
		links, e := tx.Documents(ref.Collection("enterpriseTeams").Query).GetAll()
		if e != nil {
			return nil, e
		}
		for _, doc := range links {
			team, e := orgstore.Read[teamDocument](tx, teams.Doc(doc.Ref.ID))
			if status.Code(e) == codes.NotFound {
				continue
			}
			if e != nil {
				return nil, e
			}
			scope := teamdomain.AssignmentScope{EnterpriseID: org.Enterprise, TeamScope: team.Scope, TeamManagerID: team.Manager}
			if scope.TeamManagedByEnterprise() {
				candidates[doc.Ref.ID] = team
			}
		}
		authority, e := s.managementAuthority(tx, root, "organization", organizationId, user, org)
		if e != nil {
			return nil, e
		}
		result := teamApplicationDto.Listing{Teams: []teamApplicationDto.Option{}, CanBindTeam: authority.AllowsAssignment()}
		for id, team := range candidates {
			if !validTeamID(id) || team.Disabled || team.Status != "ACTIVE" || s.TeamMember == nil {
				continue
			}
			allowed, err := s.TeamMember(tx, root, id, team.Scope, team.Manager, user)
			if err != nil {
				return nil, err
			}
			if allowed {
				result.Teams = append(result.Teams, teamApplicationDto.Option{ID: id, Name: team.Name, ManagementScope: team.Scope})
			}
		}
		return &result, nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(snapshot.Teams, func(a, b teamApplicationDto.Option) int { return strings.Compare(a.ID, b.ID) })
	return snapshot, nil
}

// CommitLineBinding records the receipt with both ends of the link.
func (s Store) CommitLineBinding(ctx context.Context, cmd teamdomain.LineBindingChange, verifiedUser string) error {
	if !validTeamID(cmd.TeamID) || !validTeamID(cmd.RequestID) || !lineid.ValidGroup(cmd.GroupID) || !account.ValidUserID(cmd.Actor) {
		return organizationDomainEntity.ErrInvalid
	}
	_, err := orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*struct{}, error) {
		ref := root.Collection("teams").Doc(cmd.TeamID)
		team, updated, err := s.managedTeam(tx, root, ref, cmd.Actor)
		if err != nil {
			return nil, err
		}
		receipt := ref.Collection("lineBindingChanges").Doc(cmd.RequestID)
		previous, err := tx.Get(receipt)
		if err == nil {
			d := previous.Data()
			if d["actorUserId"] != cmd.Actor || d["groupId"] != cmd.GroupID || d["linked"] != cmd.Linked {
				return nil, teamdomain.ErrActivationConflict
			}
			return nil, nil
		}
		if status.Code(err) != codes.NotFound {
			return nil, err
		}
		roomRef := root.Collection("teamLineGroups").Doc(cmd.GroupID)
		room, err := orgstore.Read[roomDocument](tx, roomRef)
		if err != nil {
			return nil, err
		}
		groupID, teamID := "", ""
		if cmd.Linked {
			if room.TeamID != "" || team.GroupID != "" {
				return nil, teamdomain.ErrActivationConflict
			}
			if room.LineDisconnected || room.LineEventID == "" {
				return nil, teamdomain.ErrActivationDenied
			}
			grant := root.Collection("lineGroupSetupOperators").Doc(cmd.GroupID)
			signer, err := groupapproval.Signer(tx, root, cmd.GroupID, cmd.RequestID, cmd.Actor, "team", cmd.TeamID, updated)
			if errors.Is(err, groupapproval.ErrDenied) {
				return nil, teamdomain.ErrActivationDenied
			}
			if errors.Is(err, groupapproval.ErrConflict) {
				return nil, teamdomain.ErrActivationConflict
			}
			if err != nil {
				return nil, err
			}
			if signer != verifiedUser {
				return nil, groupapproval.CheckMember(signer)
			}
			if err := tx.Delete(grant); err != nil {
				return nil, err
			}
			groupID, teamID = cmd.GroupID, cmd.TeamID
		} else if room.TeamID != cmd.TeamID || team.GroupID != cmd.GroupID {
			return nil, teamdomain.ErrActivationConflict
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "groupId", Value: groupID}}); err != nil {
			return nil, err
		}
		if err := tx.Update(roomRef, []firestore.Update{{Path: "teamId", Value: teamID}}); err != nil {
			return nil, err
		}
		return nil, tx.Create(receipt, map[string]any{"actorUserId": cmd.Actor, "groupId": cmd.GroupID, "linked": cmd.Linked, "roomApprover": verifiedUser, "at": firestore.ServerTimestamp})
	})
	return err
}

func (s Store) managedTeam(tx *firestore.Transaction, root, ref *firestore.DocumentRef, actor string) (teamDocument, time.Time, error) {
	var team teamDocument
	snap, err := tx.Get(ref)
	if err == nil {
		err = snap.DataTo(&team)
	}
	if err != nil {
		return team, time.Time{}, err
	}
	if team.Disabled || team.Status != "ACTIVE" {
		return team, time.Time{}, teamdomain.ErrActivationDenied
	}
	if s.RequireParentManager == nil {
		return team, time.Time{}, groupport.ErrUnavailable
	}
	err = s.RequireParentManager(tx, root, team.Scope, team.Manager, actor)
	if errors.Is(err, membershipapp.ErrForbidden) {
		return team, time.Time{}, teamdomain.ErrActivationDenied
	}
	if err != nil {
		return team, time.Time{}, err
	}

	return team, snap.UpdateTime, nil
}
func (s Store) GetLineBinding(ctx context.Context, actor, id string) (*string, error) {
	if !validTeamID(id) {
		return nil, organizationDomainEntity.ErrInvalid
	}
	return orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*string, error) {
		team, _, err := s.managedTeam(tx, root, root.Collection("teams").Doc(id), actor)
		if err != nil || team.GroupID == "" {
			return nil, err
		}
		return &team.GroupID, nil
	})
}

func (s Store) GroupTeam(ctx context.Context, actor, group string) (*teamApplicationDto.LinkedTeam, error) {
	if !lineid.ValidGroup(group) {
		return nil, organizationDomainEntity.ErrInvalid
	}
	if s.TeamMember == nil {
		return nil, groupport.ErrUnavailable
	}
	return orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*teamApplicationDto.LinkedTeam, error) {
		room, err := orgstore.Read[roomDocument](tx, root.Collection("teamLineGroups").Doc(group))
		if err != nil {
			return nil, err
		}
		if !validTeamID(room.TeamID) || room.LineDisconnected || room.LineEventID == "" {
			return nil, organizationDomainEntity.ErrNotFound
		}
		team, err := orgstore.Read[teamDocument](tx, root.Collection("teams").Doc(room.TeamID))
		if err != nil {
			return nil, err
		}
		if team.Disabled || team.Status != "ACTIVE" || team.GroupID != group {
			return nil, organizationDomainEntity.ErrNotFound
		}
		visible, err := s.TeamMember(tx, root, room.TeamID, team.Scope, team.Manager, actor)
		if err != nil {
			return nil, err
		}
		if !visible {
			return nil, organizationDomainEntity.ErrNotFound
		}
		return &teamApplicationDto.LinkedTeam{TeamID: room.TeamID, Name: team.Name, ManagementScope: team.Scope, ManagementID: team.Manager}, nil
	})
}
