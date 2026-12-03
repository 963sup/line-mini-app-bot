package teamdb

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"

	"cloud.google.com/go/firestore"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	membership "github.com/963sup/line-mini-app-bot/internal/business/membership"

	teamapp "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application"
	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/dto"
	teamport "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/port"
	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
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
	CreationDigest    string `firestore:"creationDigest"`
	Status            string `firestore:"status"`
	Disabled          bool   `firestore:"disabled"`
	Name              string `firestore:"name"`
	Scope             string `firestore:"managementScope"`
	Manager           string `firestore:"managementId"`
	ParentTeamID      string `firestore:"parentTeamId"`
}
type roomDocument struct {
	TeamID           string `firestore:"teamId"`
	LineDisconnected bool   `firestore:"lineDisconnected"`
	LineEventID      string `firestore:"lineEventId"`
	Name             string `firestore:"name"`
}
type Store struct {
	OrganizationScope func(*firestore.Transaction, *firestore.DocumentRef, string) (organization.Scope, error)
	EnterpriseScope   func(*firestore.Transaction, *firestore.DocumentRef, string) (enterprisedto.Scope, error)
	ConsumeBinding    func(*firestore.Transaction, *firestore.DocumentRef, authorizationdomain.Binding, time.Time, string) error
	DirectNomination  func(*firestore.Transaction, *firestore.DocumentRef, string, string) (func() error, error)

	EnterpriseRole       func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	OrganizationOwner    func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error)
	ActiveAccount        func(*firestore.Transaction, string) (bool, error)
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
		return false, teamport.ErrUnavailable
	}
	result, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*bool, error) {
		team, err := firestoretx.Read[teamDocument](tx, root.Collection("teams").Doc(teamID))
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

func (s Store) managementAuthority(tx *firestore.Transaction, root *firestore.DocumentRef, kind, id, user string, disabled bool) (teamdomain.AssignmentAuthority, error) {
	a := teamdomain.AssignmentAuthority{Disabled: disabled}
	if disabled {
		return a, nil
	}
	if kind == "enterprise" && s.EnterpriseRole != nil {
		role, err := s.EnterpriseRole(tx, root, id, user)
		a.FormalRole = role
		return a, err
	}
	if kind == "organization" && s.OrganizationOwner != nil {
		owners, err := s.OrganizationOwner(tx, root, id)
		if user != "" && slices.Contains(owners, user) {
			a.FormalRole = "owner"
		}
		return a, err
	}
	return a, nil
}

func (s Store) CreateOrganizationTeam(ctx context.Context, actor, organizationID, requestID, name, maintainer string) (string, error) {
	organization, err := uuid.Parse(organizationID)
	if err != nil || organization.String() != organizationID {
		return "", teamdomain.ErrInvalid
	}
	key, err := uuid.Parse(requestID)
	name = strings.TrimSpace(name)
	if err != nil || key.String() != requestID || key.Version() != 4 || key.Variant() != uuid.RFC4122 || name == "" || len([]rune(name)) > 120 {
		return "", teamdomain.ErrInvalid
	}
	// The stable ID scopes one creation request to its organization and actor.
	teamID := uuid.NewSHA1(organization, []byte(actor+"/"+requestID)).String()
	err = s.CommitActivation(ctx, teamdomain.Activation{Actor: actor, TeamID: teamID, Scope: "organization", ManagementID: organizationID, Maintainer: maintainer, Name: name}, false)
	return teamID, err
}

// CommitActivation checks current Team and Membership facts on each transaction attempt.
func (s Store) CommitActivation(ctx context.Context, cmd teamdomain.Activation, verifiedGroupMember bool) error {
	if !validTeamID(cmd.TeamID) || cmd.GroupID != "" && !lineid.ValidGroup(cmd.GroupID) || len(cmd.ManagementID) != 36 || uuid.Validate(cmd.ManagementID) != nil || (cmd.Scope != "organization" && cmd.Scope != "enterprise") || !identity.ValidUserID(cmd.Maintainer) {
		return teamdomain.ErrInvalid
	}
	if s.OpenMembership == nil || s.RequireParentManager == nil {
		return teamport.ErrUnavailable
	}
	_, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*struct{}, error) {
		ref := root.Collection("teams").Doc(cmd.TeamID)
		team, err := firestoretx.Read[teamDocument](tx, ref)
		unopened := status.Code(err) == codes.NotFound
		if !unopened && err != nil {
			return nil, err
		}
		if !unopened {
			if err := s.RequireParentManager(tx, root, cmd.Scope, cmd.ManagementID, cmd.Actor); err != nil {
				if errors.Is(err, membership.ErrForbidden) {
					return nil, teamdomain.ErrNotFound
				}
				return nil, err
			}
		}
		state := teamdomain.ActivationState{Active: !team.Disabled && team.Status == "ACTIVE", Scope: team.Scope, ManagementID: team.Manager, InitialMaintainer: team.InitialMaintainer}
		var roomRef *firestore.DocumentRef
		var room roomDocument
		state.Active = state.Active || unopened
		var consumeNomination func() error
		if unopened && cmd.GroupID != "" {
			roomRef = root.Collection("teamLineGroups").Doc(cmd.GroupID)
			room, err = firestoretx.Read[roomDocument](tx, roomRef)
			if err != nil {
				return nil, err
			}
			if room.TeamID != "" {
				return nil, teamdomain.ErrActivationConflict
			}
			if s.DirectNomination == nil {
				return nil, teamport.ErrUnavailable
			}
			consumeNomination, err = s.DirectNomination(tx, root, cmd.GroupID, cmd.Actor)
			if errors.Is(err, authorizationdomain.ErrDenied) {
				return nil, teamdomain.ErrActivationDenied
			}
			if err != nil {
				return nil, err
			}
			state.Disconnected = room.LineDisconnected || room.LineEventID == ""
		} else if !unopened && (team.Scope == "" || cmd.GroupID != "" && team.GroupID != cmd.GroupID) {
			return nil, teamdomain.ErrActivationConflict
		}
		var creationDigest string
		if cmd.Name != "" {
			creationDigest = firestorekey.JSONDigest([]string{cmd.Name, cmd.Maintainer})
			if !unopened && creationDigest != team.CreationDigest {
				return nil, teamdomain.ErrActivationConflict
			}
		}
		replay, err := state.Check(cmd, verifiedGroupMember)
		if err != nil {
			return nil, err
		}
		if replay {
			return nil, nil
		}
		err = s.OpenMembership(tx, root, cmd.TeamID, cmd.Scope, cmd.ManagementID, cmd.Actor, cmd.Maintainer)
		if err != nil {
			if errors.Is(err, membership.ErrForbidden) {
				return nil, teamdomain.ErrNotFound
			}
			return nil, err
		}
		if roomRef != nil {
			if err := tx.Create(ref.Collection("lineBindingChanges").Doc("activation"), map[string]any{"actorUserId": cmd.Actor, "groupId": cmd.GroupID, "linked": true, "at": firestore.ServerTimestamp}); err != nil {
				return nil, err
			}
			if err := consumeNomination(); err != nil {
				return nil, err
			}
			if err := tx.Update(roomRef, []firestore.Update{{Path: "teamId", Value: cmd.TeamID}}); err != nil {
				return nil, err
			}
		}
		fields := map[string]any{"managementScope": cmd.Scope, "managementId": cmd.ManagementID, "initialMaintainerUserId": cmd.Maintainer, "status": "ACTIVE", "groupId": cmd.GroupID, "name": room.Name}
		if cmd.Name != "" {
			fields["name"] = cmd.Name
			fields["creationDigest"] = creationDigest
		}
		return nil, tx.Create(ref, fields)
	})
	if status.Code(err) == codes.AlreadyExists {
		return teamdomain.ErrConflict
	}
	return err
}

func (s Store) RunAssignment(ctx context.Context, organizationID, teamID string, apply func(teamapp.AssignmentWork) error) error {
	_, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*struct{}, error) {
		if uuid.Validate(organizationID) != nil || !validTeamID(teamID) {
			return nil, teamdomain.ErrInvalid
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
	if w.store.OrganizationScope == nil {
		return teamdomain.AssignmentScope{}, teamport.ErrUnavailable
	}
	org, err := w.store.OrganizationScope(w.tx, w.root, w.organization.ID)
	if err != nil {
		return teamdomain.AssignmentScope{}, err
	}
	team, err := firestoretx.Read[teamDocument](w.tx, w.root.Collection("teams").Doc(w.teamID))
	if err != nil {
		return teamdomain.AssignmentScope{}, err
	}
	return teamdomain.AssignmentScope{OrganizationActive: !org.Disabled, TeamActive: team.Status == "ACTIVE", TeamDisabled: team.Disabled, EnterpriseID: org.EnterpriseID, TeamScope: team.Scope, TeamManagerID: team.Manager}, nil
}

func (w assignmentWork) Authority(enterpriseID, actor string) (teamdomain.AssignmentAuthority, error) {
	if w.store.EnterpriseScope == nil {
		return teamdomain.AssignmentAuthority{}, teamport.ErrUnavailable
	}
	ent, err := w.store.EnterpriseScope(w.tx, w.root, enterpriseID)
	if err != nil {
		return teamdomain.AssignmentAuthority{}, err
	}
	return w.store.managementAuthority(w.tx, w.root, "enterprise", enterpriseID, actor, ent.Disabled)
}

func (w assignmentWork) Save(assigned bool) error {
	link := w.organization.Collection("enterpriseTeams").Doc(w.teamID)
	if assigned {
		return w.tx.Set(link, map[string]any{"teamId": w.teamID})
	}
	return w.tx.Delete(link)
}

func (s Store) List(ctx context.Context, user string, organizationID string) (*teamdto.Listing, error) {
	snapshot, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*teamdto.Listing, error) {
		if uuid.Validate(organizationID) != nil {
			return nil, teamdomain.ErrInvalid
		}
		ref := root.Collection("organizations").Doc(organizationID)
		if s.OrganizationScope == nil {
			return nil, teamport.ErrUnavailable
		}
		org, e := s.OrganizationScope(tx, root, organizationID)
		if e != nil {
			return nil, e
		}
		visible := false
		if !org.Disabled && s.OrganizationMember != nil {
			visible, e = s.OrganizationMember(tx, root, organizationID, user)
			if e != nil {
				return nil, e
			}
		}
		if !visible {
			return nil, teamdomain.ErrNotFound
		}
		teams := root.Collection("teams")
		local, e := tx.Documents(teams.Where("managementId", "==", organizationID)).GetAll()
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
			team, e := firestoretx.Read[teamDocument](tx, teams.Doc(doc.Ref.ID))
			if status.Code(e) == codes.NotFound {
				continue
			}
			if e != nil {
				return nil, e
			}
			scope := teamdomain.AssignmentScope{EnterpriseID: org.EnterpriseID, TeamScope: team.Scope, TeamManagerID: team.Manager}
			if scope.TeamManagedByEnterprise() {
				candidates[doc.Ref.ID] = team
			}
		}
		authority, e := s.managementAuthority(tx, root, "organization", organizationID, user, org.Disabled)
		if e != nil {
			return nil, e
		}
		result := teamdto.Listing{Teams: []teamdto.Option{}, CanBindTeam: authority.AllowsAssignment()}
		for id, team := range candidates {
			if !validTeamID(id) || team.Disabled || team.Status != "ACTIVE" || s.TeamMember == nil {
				continue
			}
			allowed, err := s.TeamMember(tx, root, id, team.Scope, team.Manager, user)
			if err != nil {
				return nil, err
			}
			if allowed {
				result.Teams = append(result.Teams, teamdto.Option{ID: id, Name: team.Name, ManagementScope: team.Scope})
			}
		}
		return &result, nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(snapshot.Teams, func(a, b teamdto.Option) int { return strings.Compare(a.ID, b.ID) })
	return snapshot, nil
}

// CommitLineBinding records the receipt with both ends of the link.
func (s Store) CommitLineBinding(ctx context.Context, cmd teamdomain.LineBindingChange, verifiedUser string) error {
	if !validTeamID(cmd.TeamID) || !validTeamID(cmd.RequestID) || !lineid.ValidGroup(cmd.GroupID) || !identity.ValidUserID(cmd.Actor) {
		return teamdomain.ErrInvalid
	}
	_, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*struct{}, error) {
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
		room, err := firestoretx.Read[roomDocument](tx, roomRef)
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
			if s.ConsumeBinding == nil {
				return nil, teamport.ErrUnavailable
			}
			err := s.ConsumeBinding(tx, root, authorizationdomain.Binding{Group: cmd.GroupID, Request: cmd.RequestID, Actor: cmd.Actor, Kind: "team", Target: cmd.TeamID}, updated, verifiedUser)
			if errors.Is(err, authorizationdomain.ErrDenied) {
				return nil, teamdomain.ErrActivationDenied
			}
			if errors.Is(err, authorizationdomain.ErrConflict) {
				return nil, teamdomain.ErrActivationConflict
			}
			if err != nil {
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
		return team, time.Time{}, teamport.ErrUnavailable
	}
	err = s.RequireParentManager(tx, root, team.Scope, team.Manager, actor)
	if errors.Is(err, membership.ErrForbidden) {
		return team, time.Time{}, teamdomain.ErrActivationDenied
	}
	if err != nil {
		return team, time.Time{}, err
	}

	return team, snap.UpdateTime, nil
}

func (s Store) GetLineBinding(ctx context.Context, actor, id string) (*string, error) {
	if !validTeamID(id) {
		return nil, teamdomain.ErrInvalid
	}
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*string, error) {
		team, _, err := s.managedTeam(tx, root, root.Collection("teams").Doc(id), actor)
		if err != nil || team.GroupID == "" {
			return nil, err
		}
		return &team.GroupID, nil
	})
}

func (s Store) GroupTeam(ctx context.Context, actor, group string) (*teamdto.LinkedTeam, error) {
	if !lineid.ValidGroup(group) {
		return nil, teamdomain.ErrInvalid
	}
	if s.TeamMember == nil {
		return nil, teamport.ErrUnavailable
	}
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*teamdto.LinkedTeam, error) {
		room, err := firestoretx.Read[roomDocument](tx, root.Collection("teamLineGroups").Doc(group))
		if err != nil {
			return nil, err
		}
		if !validTeamID(room.TeamID) || room.LineDisconnected || room.LineEventID == "" {
			return nil, teamdomain.ErrNotFound
		}
		team, err := firestoretx.Read[teamDocument](tx, root.Collection("teams").Doc(room.TeamID))
		if err != nil {
			return nil, err
		}
		if team.Disabled || team.Status != "ACTIVE" || team.GroupID != group {
			return nil, teamdomain.ErrNotFound
		}
		visible, err := s.TeamMember(tx, root, room.TeamID, team.Scope, team.Manager, actor)
		if err != nil {
			return nil, err
		}
		if !visible {
			return nil, teamdomain.ErrNotFound
		}
		return &teamdto.LinkedTeam{TeamID: room.TeamID, Name: team.Name, ManagementScope: team.Scope, ManagementID: team.Manager}, nil
	})
}

// MembershipParent supplies the current management scope in Membership's transaction.
func MembershipParent(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (scope, parent string, active bool, err error) {
	team, err := firestoretx.Read[teamDocument](tx, root.Collection("teams").Doc(id))
	return team.Scope, team.Manager, team.Status == "ACTIVE" && !team.Disabled, err
}
