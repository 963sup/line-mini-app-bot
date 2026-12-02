package organizationdb

import (
	"context"
	"slices"
	"strconv"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	"github.com/963sup/line-mini-app-bot/internal/business/organization/internal/application/dto"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s Store) GetOwners(ctx context.Context, id, actor string) (*dto.OwnerGovernance, error) {
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, organization.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*dto.OwnerGovernance, error) {
		return s.readGovernance(tx, root, id, actor)
	})
}

func (s Store) readGovernance(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) (*dto.OwnerGovernance, error) {
	if !organization.ValidID(id) {
		return nil, organization.ErrNotFound
	}
	scope, err := ResourceScope(tx, root, id)
	if status.Code(err) == codes.NotFound || err == nil && scope.Disabled {
		return nil, organization.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if s.ActiveAccount == nil {
		return nil, organization.ErrNotFound
	}
	owners, revision, err := s.EffectiveOwners(tx, root, id)
	if err != nil {
		return nil, err
	}
	if revision < 1 || !slices.Contains(owners, actor) {
		return nil, organization.ErrNotFound
	}
	return &dto.OwnerGovernance{Revision: revision, Owners: owners}, nil
}

func (s Store) SetOwner(ctx context.Context, id, actor, memberRef string, revision int64, promote bool) error {
	_, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, organization.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*struct{}, error) {
		current, err := s.readGovernance(tx, root, id, actor)
		if err != nil {
			return nil, err
		}
		if revision != current.Revision {
			return nil, organization.ErrConflict
		}
		if memberRef == membership.MemberRef(id, actor) {
			return nil, organization.ErrInvalid
		}
		assigned, _, err := ownerRevision(tx, root, id)
		if err != nil {
			return nil, err
		}
		target := ""
		for _, candidate := range assigned {
			if membership.MemberRef(id, candidate) == memberRef {
				target = candidate
				break
			}
		}
		if promote {
			if s.FormalRoster == nil {
				return nil, organization.ErrNotFound
			}
			members, err := s.FormalRoster(tx, root, id)
			if err != nil {
				return nil, err
			}
			for _, candidate := range members {
				if membership.MemberRef(id, candidate) == memberRef {
					target = candidate
					break
				}
			}
			if !slices.Contains(members, target) {
				return nil, organization.ErrInvalid
			}
			active, err := s.ActiveAccount(tx, target)
			if err != nil {
				return nil, err
			}
			if !active {
				return nil, organization.ErrInvalid
			}
			if slices.Contains(assigned, target) {
				return nil, nil
			}
			assigned = append(assigned, target)
		} else {
			if target == "" {
				return nil, organization.ErrInvalid
			}
			assigned = slices.DeleteFunc(assigned, func(owner string) bool { return owner == target })
		}
		action := "owner_demoted"
		if promote {
			action = "owner_promoted"
		}
		return nil, writeOwners(tx, root, id, assigned, current.Revision, actor, target, action)
	})
	return err
}

// RemoveDepartingOwner runs before Membership writes the departure. A stored
// assignment is removed even if its account was no longer effective.
func (s Store) RemoveDepartingOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor, target string) error {
	assigned, revision, err := ownerRevision(tx, root, id)
	if err != nil || !slices.Contains(assigned, target) {
		return err
	}
	effective, _, err := s.EffectiveOwners(tx, root, id)
	if err != nil {
		return err
	}
	if slices.Contains(effective, target) && len(effective) == 1 {
		return organization.ErrConflict
	}
	assigned = slices.DeleteFunc(assigned, func(owner string) bool { return owner == target })
	return writeOwners(tx, root, id, assigned, revision, actor, target, "owner_departed")
}

func writeOwners(tx *firestore.Transaction, root *firestore.DocumentRef, id string, owners []string, revision int64, actor, target, action string) error {
	if revision < 1 || revision >= 1<<53-1 {
		return organization.ErrConflict
	}
	slices.Sort(owners)
	if err := tx.Update(ownerState(root, id), []firestore.Update{
		{Path: "ownerUserIds", Value: owners},
		{Path: "membershipOwnerVersion", Value: revision + 1},
	}); err != nil {
		return err
	}
	return tx.Create(root.Collection("organizations").Doc(id).Collection("ownerChanges").Doc(strconv.FormatInt(revision+1, 10)), map[string]any{
		"action": action, "actorUserId": actor, "targetUserId": target,
		"previousRevision": revision, "revision": revision + 1, "at": firestore.ServerTimestamp,
	})
}
