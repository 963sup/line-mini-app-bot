package firestore

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"cloud.google.com/go/firestore"
	project "github.com/963sup/line-mini-app-bot/internal/business/project"
	"github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

// readProject resolves project-owned grants against current qualifications in the same transaction.
func (s *Store) readProject(tx *firestore.Transaction, snap *firestore.DocumentSnapshot, readErr error, scope port.Scope) (entity.Project, error) {
	p, err := decodeProject(snap, readErr, scope)
	if err != nil {
		return entity.Project{}, err
	}
	if p.Visibility != "private" && p.Visibility != "public" || !p.BaseRole.ValidBase() {
		return entity.Project{}, entity.ErrUnavailable
	}
	role, err := s.viewerRole(tx, scope, p)
	if err != nil {
		return entity.Project{}, err
	}
	if !role.CanRead() {
		return entity.Project{}, project.ErrNotFound
	}
	p.ViewerRole, p.ViewerID = role, scope.Actor
	return p, nil
}

func (s *Store) viewerRole(tx *firestore.Transaction, scope port.Scope, p entity.Project) (entity.Role, error) {
	role := entity.None
	if p.Visibility == "public" {
		role = entity.Read
	}
	if scope.Actor != "" {
		if s.Access.ActiveAccount == nil {
			return entity.None, entity.ErrUnavailable
		}
		active, err := s.Access.ActiveAccount(tx, scope.Actor)
		if err != nil || !active {
			return entity.None, err
		}
	}
	if scope.OwnerType == "organization" {
		if s.Access.OrganizationOwners == nil {
			return entity.None, entity.ErrUnavailable
		}
		owners, err := s.Access.OrganizationOwners(tx, s.channel(), p.OwnerID)
		if err != nil || len(owners) == 0 {
			return entity.None, err
		}
		if slices.Contains(owners, scope.Actor) {
			return entity.Admin, nil
		}
	} else if scope.Actor == p.OwnerID {
		return entity.Admin, nil
	}
	if scope.Actor == "" {
		return role, nil
	}

	var generation int64
	if scope.OwnerType == "organization" {
		if s.Access.MemberGeneration == nil {
			return entity.None, entity.ErrUnavailable
		}
		var err error
		generation, err = s.Access.MemberGeneration(tx, s.channel(), p.OwnerID, scope.Actor)
		if err != nil {
			return entity.None, err
		}
		if generation > 0 {
			role = role.With(p.BaseRole)
		}
	}
	var teams []string
	var loadedTeams bool
	for _, grant := range p.Grants {
		switch grant.SubjectType {
		case "user":
			if grant.SubjectID == scope.Actor && (grant.MemberGeneration == 0 || grant.MemberGeneration == generation) {
				role = role.With(grant.Role)
			}
		case "team":
			if generation == 0 {
				continue
			}
			if !loadedTeams {
				if s.Access.ActorTeams == nil {
					return entity.None, entity.ErrUnavailable
				}
				var err error
				teams, err = s.Access.ActorTeams(tx, s.channel(), scope.OwnerID, scope.Actor)
				if err != nil {
					return entity.None, err
				}
				loadedTeams = true
			}
			if slices.Contains(teams, grant.SubjectID) {
				role = role.With(grant.Role)
			}
		default:
			return entity.None, entity.ErrUnavailable
		}
	}
	return role, nil
}

func (s *Store) ChangeAccess(ctx context.Context, scope port.Scope, id string, change entity.AccessChange) error {
	if !change.Valid(scope.OwnerType) {
		return entity.ErrInput
	}
	ref := s.ownerDoc(scope.OwnerType, scope.OwnerID).Collection("projects").Doc(id)
	request := firestorekey.JSONDigest(change)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		p, err := s.readProject(tx, snap, err, scope)
		if err != nil {
			return err
		}
		if p.ViewerRole != entity.Admin {
			return entity.ErrForbidden
		}
		receipt := ref.Collection("changes").Doc(strconv.FormatInt(change.Version+1, 10))
		if p.Version != change.Version {
			if p.Version == change.Version+1 {
				row, err := tx.Get(receipt)
				if err == nil && row.Data()["actorId"] == scope.Actor && row.Data()["request"] == request {
					return nil
				}
				if err != nil && status.Code(err) != codes.NotFound {
					return err
				}
			}
			return entity.ErrConflict
		}
		before := map[string]string{}
		after := map[string]string{}
		action := "project_access_changed"
		if change.SubjectType == "" {
			if change.Visibility == "public" && scope.OwnerType == "organization" {
				allowed, err := s.canPublish(tx, scope.OwnerID)
				if err != nil {
					return err
				}
				if !allowed {
					return entity.ErrForbidden
				}
			}
			if change.Visibility == p.Visibility && change.BaseRole == p.BaseRole {
				return nil
			}
			before["visibility"], before["baseRole"] = p.Visibility, string(p.BaseRole)
			p.Visibility, p.BaseRole = change.Visibility, change.BaseRole
			after["visibility"], after["baseRole"] = p.Visibility, string(p.BaseRole)
		} else {
			action = "project_grant_changed"
			grant := entity.Grant{SubjectType: change.SubjectType, SubjectID: change.SubjectID, Role: change.Role}
			if change.Role != "" {
				if grant.SubjectType == "team" {
					if s.Access.OrganizationTeam == nil {
						return entity.ErrUnavailable
					}
					eligible, err := s.Access.OrganizationTeam(tx, s.channel(), scope.OwnerID, grant.SubjectID)
					if err != nil {
						return err
					}
					if !eligible {
						return project.ErrNotFound
					}
				} else {
					active, err := s.Access.ActiveAccount(tx, grant.SubjectID)
					if err != nil {
						return err
					}
					if !active {
						return project.ErrNotFound
					}
					if scope.OwnerType == "organization" {
						grant.MemberGeneration, err = s.Access.MemberGeneration(tx, s.channel(), scope.OwnerID, grant.SubjectID)
						if err != nil {
							return err
						}
					}
				}
			}
			pos := slices.IndexFunc(p.Grants, func(g entity.Grant) bool { return g.SubjectType == grant.SubjectType && g.SubjectID == grant.SubjectID })
			if pos >= 0 {
				before["role"] = string(p.Grants[pos].Role)
				if grant.Role == "" {
					p.Grants = slices.Delete(p.Grants, pos, pos+1)
				} else if p.Grants[pos] == grant {
					return nil
				} else {
					p.Grants[pos] = grant
				}
			} else if grant.Role != "" {
				p.Grants = append(p.Grants, grant)
			} else {
				return nil
			}
			after["role"] = string(grant.Role)
		}
		p.Version++
		p.UpdatedAt = time.Now().UTC()
		if err := tx.Set(ref, encodeProject(p)); err != nil {
			return err
		}
		return tx.Create(receipt, map[string]any{"action": action, "request": request, "actorId": scope.Actor, "ownerType": scope.OwnerType, "ownerId": scope.OwnerID, "projectId": p.ID, "subjectType": change.SubjectType, "subjectId": change.SubjectID, "previous": before, "current": after, "version": p.Version, "at": p.UpdatedAt})
	})
}

// canPublish applies the organization's current enterprise policy inside the access change transaction.
func (s *Store) canPublish(tx *firestore.Transaction, organizationID string) (bool, error) {
	if s.Access.OrganizationScope == nil {
		return false, entity.ErrUnavailable
	}
	root := s.channel()
	org, err := s.Access.OrganizationScope(tx, root, organizationID)
	if err != nil || org.Disabled {
		return false, err
	}
	if org.EnterpriseID == "" {
		return true, nil
	}
	if s.Access.EnterpriseScope == nil {
		return false, entity.ErrUnavailable
	}
	enterprise, err := s.Access.EnterpriseScope(tx, root, org.EnterpriseID)
	return !enterprise.Disabled && !enterprise.PrivateProjectsOnly, err
}
