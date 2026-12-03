package firestore

import (
	"context"
	"slices"
	"strings"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Store) teamPermissions(tx *firestore.Transaction, repo repository.Repository, actor string) (auth.RepositoryPermissions, error) {
	ids, err := s.RepositoryTeams(tx, s.channel(), repo.OwnerID, actor)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	refs := make([]*firestore.DocumentRef, 0, len(ids))
	for _, id := range ids {
		refs = append(refs, s.repositoryRef(repo.ID).Collection("teamGrants").Doc(id))
	}
	rows, err := tx.GetAll(refs)
	if err != nil {
		return 0, err
	}
	var permissions auth.RepositoryPermissions
	for _, row := range rows {
		if row.Exists() {
			role, err := teamGrantRole(row)
			if err != nil {
				return 0, err
			}
			permissions |= role.Permissions()
		}
	}
	return permissions, nil
}

func teamGrantRole(snapshot *firestore.DocumentSnapshot) (auth.RepositoryRole, error) {
	var grant struct {
		Role auth.RepositoryRole `firestore:"role"`
	}
	if err := snapshot.DataTo(&grant); err != nil {
		return "", err
	}
	if !grant.Role.Valid() {
		return "", repository.ErrUnavailable
	}
	return grant.Role, nil
}

func (s *Store) ChangeTeamGrant(ctx context.Context, change repository.TeamGrantChange) error {
	if !change.Valid() {
		return repository.ErrInput
	}
	id, actor, teamID, requestID, role := change.RepositoryID, change.Actor, change.TeamID, change.RequestID, change.Role
	if !s.ready() || s.OrganizationTeamRole == nil || s.ActiveAccount == nil {
		return repository.ErrUnavailable
	}
	ref := s.repositoryRef(id)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(ref))
		if err != nil {
			return err
		}
		if !current.ReadableState() || current.Status == "ARCHIVED" && role != "" || current.OwnerType != repository.OwnerOrganization {
			return repository.ErrNotFound
		}
		owners, permissions, err := s.repositoryPermissions(tx, current, actor)
		if err != nil {
			return err
		}
		if len(owners) == 0 {
			return repository.ErrNotFound
		}
		eligible, teamRole, err := s.OrganizationTeamRole(tx, s.channel(), current.OwnerID, teamID, actor)
		if status.Code(err) == codes.NotFound || err == nil && !eligible {
			return repository.ErrNotFound
		}
		if err != nil {
			return err
		}
		admin := permissions.Allows(auth.ManageRepositoryAccess) || current.Status == "ARCHIVED" && permissions.Allows(auth.ChangeRepositoryArchive)
		if !admin && (role != "" || teamRole != "maintainer") {
			return repository.ErrNotFound
		}
		receipt := ref.Collection("teamGrantChanges").Doc(requestID)
		snapshot, err := tx.Get(receipt)
		if err == nil {
			fields := snapshot.Data()
			if fields["actorUserId"] != actor || fields["teamId"] != teamID || fields["role"] != string(role) {
				return repository.ErrConflict
			}
			return nil
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		grant := ref.Collection("teamGrants").Doc(teamID)
		var previous auth.RepositoryRole
		snapshot, err = tx.Get(grant)
		if err == nil {
			previous, err = teamGrantRole(snapshot)
			if err != nil {
				return err
			}
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		if !admin && previous == "" {
			return repository.ErrNotFound
		}
		if role != previous {
			if role == "" {
				err = tx.Delete(grant)
			} else {
				err = tx.Set(grant, map[string]any{"role": role})
			}
			if err != nil {
				return err
			}
		}
		return tx.Create(receipt, map[string]any{
			"actorUserId": actor, "repositoryId": id, "organizationId": current.OwnerID,
			"teamId": teamID, "previousRole": previous, "role": role, "changed": previous != role, "committedAt": firestore.ServerTimestamp,
		})
	})
}

func (s *Store) TeamRepositories(ctx context.Context, actor, teamID, cursor string) (dto.TeamRepositoriesPage, error) {
	page := dto.TeamRepositoriesPage{}
	if !identity.ValidUserID(actor) || !auth.ValidUUID(teamID) {
		return page, repository.ErrInput
	}
	if !s.ready() || s.ActiveAccount == nil || s.FormalOwners == nil || s.RepositoryTeamScope == nil || s.OrganizationTeamRole == nil {
		return page, repository.ErrUnavailable
	}
	scope := []string{s.ChannelID, actor, teamID, "team-repositories"}
	var after string
	if cursor != "" {
		var valid bool
		after, valid = firestorekey.DecodeCursor(cursor, scope)
		if !valid || !repository.ValidID(after) {
			return page, repository.ErrCursor
		}
	}
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		page = dto.TeamRepositoriesPage{Items: []dto.TeamRepositoryAccess{}}
		active, err := s.ActiveAccount(tx, actor)
		if err != nil {
			return err
		}
		if !active {
			return repository.ErrNotFound
		}
		owner, sources, err := s.RepositoryTeamScope(tx, s.channel(), teamID)
		if err != nil {
			return err
		}
		if owner == "" {
			return repository.ErrNotFound
		}
		eligible, teamRole, err := s.OrganizationTeamRole(tx, s.channel(), owner, teamID, actor)
		if err != nil {
			return err
		}
		owners, err := s.FormalOwners(tx, s.channel(), owner)
		if err != nil {
			return err
		}
		if !eligible || owners == nil || teamRole == "" && !slices.Contains(owners, actor) {
			return repository.ErrNotFound
		}
		query := s.channel().Collection("repositories").Where("ownerId", "==", owner).OrderBy(firestore.DocumentID, firestore.Asc)
		if after != "" {
			query = query.StartAfter(after)
		}
		const size = 10
		rows := tx.Documents(query)
		defer rows.Stop()
		for {
			row, err := rows.Next()
			if err == iterator.Done {
				break
			}
			if err != nil {
				return err
			}
			current, err := decode(row, nil)
			if err != nil {
				return err
			}
			if !current.ReadableState() || current.OwnerType != repository.OwnerOrganization {
				continue
			}
			refs := make([]*firestore.DocumentRef, 0, len(sources))
			for _, id := range sources {
				refs = append(refs, row.Ref.Collection("teamGrants").Doc(id))
			}
			grants, err := tx.GetAll(refs)
			if err != nil {
				return err
			}
			item := dto.TeamRepositoryAccess{ID: current.ID, Name: current.Name}
			for _, grant := range grants {
				if !grant.Exists() {
					continue
				}
				role, err := teamGrantRole(grant)
				if err != nil {
					return err
				}
				item.Sources = append(item.Sources, dto.TeamGrant{TeamID: grant.Ref.ID, Role: string(role)})
			}
			if len(item.Sources) == 0 {
				continue
			}
			_, permissions, err := s.repositoryPermissions(tx, current, actor)
			if err != nil {
				return err
			}
			if !permissions.Allows(auth.ViewRepository) {
				continue
			}
			item.CanRemove = len(owners) > 0 && item.Sources[0].TeamID == teamID &&
				(teamRole == "maintainer" || permissions.Allows(auth.ManageRepositoryAccess))
			if len(page.Items) == size {
				page.NextCursor = firestorekey.EncodeCursor(scope, page.Items[size-1].ID)
				break
			}
			page.Items = append(page.Items, item)
		}
		return nil
	}, firestore.ReadOnly)
	return page, err
}

func (s *Store) TeamGrantOptions(ctx context.Context, actor, id string) ([]dto.TeamGrantOption, error) {
	if !identity.ValidUserID(actor) || !repository.ValidID(id) {
		return nil, repository.ErrNotFound
	}
	if !s.ready() || s.TeamCandidates == nil {
		return nil, repository.ErrUnavailable
	}
	var result []dto.TeamGrantOption
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(s.repositoryRef(id)))
		if err != nil {
			return err
		}
		if current.OwnerType != repository.OwnerOrganization {
			return repository.ErrNotFound
		}
		if err := s.requireManager(tx, actor, current); err != nil {
			return err
		}
		teams, err := s.TeamCandidates(tx, s.channel(), current.OwnerID)
		if err != nil {
			return err
		}
		grants, err := tx.Documents(s.repositoryRef(id).Collection("teamGrants").Query).GetAll()
		if err != nil {
			return err
		}
		roles := make(map[string]auth.RepositoryRole, len(grants))
		for _, grant := range grants {
			if _, eligible := teams[grant.Ref.ID]; !eligible {
				continue
			}
			role, err := teamGrantRole(grant)
			if err != nil {
				return err
			}
			roles[grant.Ref.ID] = role
		}
		result = make([]dto.TeamGrantOption, 0, len(teams))
		for key, name := range teams {
			result = append(result, dto.TeamGrantOption{Name: name, TeamGrant: dto.TeamGrant{TeamID: key, Role: string(roles[key])}})
		}
		slices.SortFunc(result, func(a, b dto.TeamGrantOption) int {
			if byName := strings.Compare(a.Name, b.Name); byName != 0 {
				return byName
			}
			return strings.Compare(a.TeamID, b.TeamID)
		})
		return nil
	}, firestore.ReadOnly)
	return result, err
}
