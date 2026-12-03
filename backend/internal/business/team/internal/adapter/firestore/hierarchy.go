package teamdb

import (
	"time"

	"context"
	"math"
	"slices"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	teamport "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/port"
	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func organizationTeam(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (teamDocument, error) {
	team, err := firestoretx.Read[teamDocument](tx, root.Collection("teams").Doc(id))
	if status.Code(err) == codes.NotFound {
		return teamDocument{}, teamdomain.ErrNotFound
	}
	if err != nil {
		return teamDocument{}, err
	}
	if team.Disabled || team.Status != "ACTIVE" || team.Scope != "organization" || !organization.ValidID(team.Manager) {
		return teamDocument{}, teamdomain.ErrNotFound
	}
	return team, nil
}

// parentChain checks the entire chain and returns nearest ancestors first.
func parentChain(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID, childID, parentID string) ([]string, error) {
	seen := map[string]bool{childID: true}
	ancestors := []string{}
	for parentID != "" {
		if !validTeamID(parentID) || seen[parentID] {
			return nil, teamdomain.ErrConflict
		}
		parent, err := organizationTeam(tx, root, parentID)
		if err != nil {
			return ancestors, err
		}
		if parent.Manager != organizationID {
			return nil, teamdomain.ErrNotFound
		}
		seen[parentID] = true
		ancestors = append(ancestors, parentID)
		parentID = parent.ParentTeamID
	}
	return ancestors, nil
}

func (s Store) SetParent(ctx context.Context, actor, teamID, parentID string) error {
	if !identity.ValidUserID(actor) || !validTeamID(teamID) || parentID != "" && !validTeamID(parentID) {
		return teamdomain.ErrInvalid
	}
	if s.OrganizationOwner == nil {
		return teamport.ErrUnavailable
	}
	_, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*struct{}, error) {
		child, err := organizationTeam(tx, root, teamID)
		if err != nil {
			return nil, err
		}
		owners, err := s.OrganizationOwner(tx, root, child.Manager)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(owners, actor) {
			return nil, teamdomain.ErrNotFound
		}
		if _, err := parentChain(tx, root, child.Manager, teamID, parentID); err != nil {
			return nil, err
		}
		if child.ParentTeamID == parentID {
			return nil, nil
		}
		topology := root.Collection("teamTopologies").Doc(child.Manager)
		state, err := firestoretx.Read[struct {
			Version int64 `firestore:"version"`
		}](tx, topology)
		if status.Code(err) != codes.NotFound && err != nil {
			return nil, err
		}
		if err == nil && (state.Version < 1 || state.Version == math.MaxInt64) {
			return nil, teamport.ErrUnavailable
		}
		if err := tx.Set(topology, map[string]int64{"version": state.Version + 1}); err != nil {
			return nil, err
		}
		var storedParent any = parentID
		if parentID == "" {
			storedParent = firestore.Delete
		}
		return nil, tx.Update(root.Collection("teams").Doc(teamID), []firestore.Update{{Path: "parentTeamId", Value: storedParent}})
	})
	return err
}

func (s Store) Ancestors(ctx context.Context, actor, teamID string) ([]string, error) {
	if !identity.ValidUserID(actor) || !validTeamID(teamID) {
		return nil, teamdomain.ErrInvalid
	}
	if s.OrganizationMember == nil || s.ActiveAccount == nil {
		return nil, teamport.ErrUnavailable
	}
	result, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*[]string, error) {
		child, err := organizationTeam(tx, root, teamID)
		if err != nil {
			return nil, err
		}
		active, err := s.ActiveAccount(tx, actor)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, teamdomain.ErrNotFound
		}
		member, err := s.OrganizationMember(tx, root, child.Manager, actor)
		if err != nil {
			return nil, err
		}
		if !member {
			return nil, teamdomain.ErrNotFound
		}
		ancestors, err := parentChain(tx, root, child.Manager, teamID, child.ParentTeamID)
		return &ancestors, err
	})
	if err != nil {
		return nil, err
	}
	return *result, nil
}

// RepositoryTeams returns organization-local direct and ancestor team IDs
// backed by an effective direct membership. An inactive ancestor ends that
// branch without revoking the descendant's independent direct relationship.
func RepositoryTeams(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID string, candidates []string, member func(string) (bool, error)) ([]string, error) {
	var ids []string
	qualified := make(map[string]bool)
	for _, id := range candidates {
		active, err := member(id)
		if err != nil {
			return nil, err
		}
		if !active {
			continue
		}
		owner, sources, err := RepositoryTeamScope(tx, root, id)
		if err != nil {
			return nil, err
		}
		if owner != organizationID {
			continue
		}
		for _, source := range sources {
			if !qualified[source] {
				ids = append(ids, source)
				qualified[source] = true
			}
		}
	}
	return ids, nil
}

// RepositoryTeamScope returns the organization and live ancestry for a
// repository relationship, including the target team as the first source.
func RepositoryTeamScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (string, []string, error) {
	if !validTeamID(id) {
		return "", nil, nil
	}
	child, err := organizationTeam(tx, root, id)
	if err == teamdomain.ErrNotFound {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	ancestors, err := parentChain(tx, root, child.Manager, id, child.ParentTeamID)
	if err != nil && err != teamdomain.ErrNotFound {
		return "", nil, err
	}
	return child.Manager, append([]string{id}, ancestors...), nil
}

// RepositoryTeamCandidates supplies active teams owned by one organization.
func RepositoryTeamCandidates(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID string) (map[string]string, error) {
	rows, err := tx.Documents(root.Collection("teams").Where("managementId", "==", organizationID)).GetAll()
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for _, row := range rows {
		var team teamDocument
		if err := row.DataTo(&team); err != nil {
			return nil, err
		}
		if validTeamID(row.Ref.ID) && team.Scope == "organization" && team.Manager == organizationID && !team.Disabled && team.Status == "ACTIVE" {
			result[row.Ref.ID] = team.Name
		}
	}
	return result, nil
}

// RepositoryDelegationPath records each live link that a team grant traverses.
func RepositoryDelegationPath(tx *firestore.Transaction, root *firestore.DocumentRef, org, id string) (map[string]string, error) {
	owner, chain, err := RepositoryTeamScope(tx, root, id)
	if err != nil || owner != org {
		return nil, err
	}
	result := make(map[string]string, len(chain))
	stamp := ""
	for _, node := range chain {
		row, err := tx.Get(root.Collection("teams").Doc(node))
		if err != nil {
			return nil, err
		}
		stamp += "/" + node + "@" + row.UpdateTime.UTC().Format(time.RFC3339Nano)
		result[node] = stamp
	}
	return result, nil
}
