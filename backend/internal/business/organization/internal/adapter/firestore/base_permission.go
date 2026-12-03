package organizationdb

import (
	"context"
	"errors"
	"strconv"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	"github.com/963sup/line-mini-app-bot/internal/business/organization/internal/application/dto"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func basePermission(doc organizationDocument) (dto.BasePermission, error) {
	role, version := doc.BaseRole, doc.BasePermissionVersion
	if role == "" && version == 0 {
		role, version = auth.RoleNone, 1
	}
	if !role.ValidOrganizationBase() || version < 1 || version >= 1<<53 {
		return dto.BasePermission{}, errors.New("invalid stored organization base permission")
	}
	return dto.BasePermission{Role: role, Version: version}, nil
}

// BaseRepositoryRole returns a grant only for a current organization member.
func (s Store) BaseRepositoryRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) (auth.RepositoryRole, error) {
	role, _, err := s.BaseRepositoryGrant(tx, root, id, actor)
	return role, err
}

func (s Store) BaseRepositoryGrant(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) (auth.RepositoryRole, int64, error) {
	doc, err := firestoretx.Read[organizationDocument](tx, root.Collection("organizations").Doc(id))
	if status.Code(err) == codes.NotFound {
		return auth.RoleNone, 0, nil
	}
	if err != nil {
		return auth.RoleNone, 0, err
	}
	state, err := basePermission(doc)
	if err != nil || state.Role == auth.RoleNone {
		return auth.RoleNone, 0, err
	}
	member, err := s.organizationVisible(tx, root, id, actor, doc)
	if err != nil || !member {
		return auth.RoleNone, 0, err
	}
	return state.Role, state.Version, nil
}

func (s Store) GetBasePermission(ctx context.Context, id, actor string) (*dto.BasePermission, error) {
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, organization.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*dto.BasePermission, error) {
		if _, err := s.readGovernance(tx, root, id, actor); err != nil {
			return nil, err
		}
		doc, err := firestoretx.Read[organizationDocument](tx, root.Collection("organizations").Doc(id))
		if err != nil {
			return nil, err
		}
		state, err := basePermission(doc)
		return &state, err
	})
}

func (s Store) SetBasePermission(ctx context.Context, id, actor string, role auth.RepositoryRole, expectedVersion int64) (*dto.BasePermission, error) {
	if !role.ValidOrganizationBase() || expectedVersion < 1 || expectedVersion >= 1<<53 {
		return nil, organization.ErrInvalid
	}
	if !organization.ValidID(id) {
		return nil, organization.ErrNotFound
	}
	var denied bool
	state, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, organization.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*dto.BasePermission, error) {
		denied = false
		ref := root.Collection("organizations").Doc(id)
		doc, err := firestoretx.Read[organizationDocument](tx, ref)
		if err != nil {
			return nil, err
		}
		if doc.Disabled {
			return nil, organization.ErrNotFound
		}
		if _, err := s.readGovernance(tx, root, id, actor); err != nil {
			if !errors.Is(err, organization.ErrNotFound) || s.ActiveAccount == nil {
				return nil, err
			}
			active, err := s.ActiveAccount(tx, actor)
			if err != nil {
				return nil, err
			}
			if !active {
				return nil, organization.ErrNotFound
			}
			denied = true
			return nil, tx.Create(ref.Collection("governanceDenials").NewDoc(), map[string]any{
				"actorUserId": actor, "action": "base_permission_changed", "at": firestore.ServerTimestamp,
			})
		}
		current, err := basePermission(doc)
		if err != nil {
			return nil, err
		}
		receipt := ref.Collection("basePermissionChanges").Doc(strconv.FormatInt(current.Version, 10))
		if current.Role == role && current.Version > 1 && expectedVersion == current.Version-1 {
			prior, err := tx.Get(receipt)
			if err != nil {
				return nil, err
			}
			if prior.Data()["actorUserId"] == actor {
				return &current, nil
			}
		}
		if current.Version != expectedVersion {
			return nil, organization.ErrConflict
		}
		if current.Role == role {
			return &current, nil
		}
		if current.Version == 1<<53-1 {
			return nil, organization.ErrConflict
		}
		next := dto.BasePermission{Role: role, Version: current.Version + 1}
		if err := tx.Update(ref, []firestore.Update{
			{Path: "baseRole", Value: next.Role},
			{Path: "basePermissionVersion", Value: next.Version},
		}); err != nil {
			return nil, err
		}
		return &next, tx.Create(ref.Collection("basePermissionChanges").Doc(strconv.FormatInt(next.Version, 10)), map[string]any{
			"action": "base_permission_changed", "actorUserId": actor, "previousRole": current.Role,
			"role": next.Role, "version": next.Version, "at": firestore.ServerTimestamp,
		})
	})
	if err == nil && denied {
		return nil, organization.ErrNotFound
	}
	return state, err
}
