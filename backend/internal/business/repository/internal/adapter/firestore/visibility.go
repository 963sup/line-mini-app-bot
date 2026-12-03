package firestore

import (
	"context"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	entity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Store) VisibilitySettings(ctx context.Context, actor, id string) (result entity.VisibilitySettings, err error) {
	if !entity.ValidID(id) {
		return result, entity.ErrNotFound
	}
	if !s.ready() {
		return result, entity.ErrUnavailable
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := s.collaborationOwner(tx, id, actor)
		if err != nil {
			return err
		}
		result, err = s.visibilitySettings(tx, current, actor)
		return err
	}, firestore.ReadOnly)
	return result, err
}

func (s *Store) visibilitySettings(tx *firestore.Transaction, current entity.Repository, actor string) (entity.VisibilitySettings, error) {
	view := entity.VisibilitySettings{Visibility: current.Visibility, Version: current.Version}
	var revision int64
	if current.OwnerType == entity.OwnerOrganization && s.EnterpriseAudienceRevision != nil {
		var err error
		revision, err = s.EnterpriseAudienceRevision(tx, s.channel(), current.OwnerID, actor)
		if err != nil {
			return entity.VisibilitySettings{}, err
		}
	}
	view.EnterpriseAudienceRevision = revision
	if view.Visibility == entity.Internal && (revision == 0 || current.EnterpriseLinkRevision != revision) {
		view.Visibility = entity.Private
	}
	return view, nil
}

func (s *Store) ChangeVisibility(ctx context.Context, actor, id string, target entity.Visibility, version, expectedEnterpriseRevision int64) (result entity.VisibilitySettings, err error) {
	if !entity.ValidID(id) || version < 1 || version >= repository.MaxResourceNumber {
		return result, entity.ErrInput
	}
	if !s.ready() {
		return result, entity.ErrUnavailable
	}
	ref := s.repositoryRef(id)
	receipt := ref.Collection("changes").Doc(strconv.FormatInt(version+1, 10))
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := s.collaborationOwner(tx, id, actor)
		if err != nil {
			return err
		}
		result, err = s.visibilitySettings(tx, current, actor)
		if err != nil {
			return err
		}
		if current.Status != "ACTIVE" {
			return entity.ErrConflict
		}
		revision := result.EnterpriseAudienceRevision
		if revision != expectedEnterpriseRevision {
			return entity.ErrConflict
		}
		if !target.ValidFor(current.OwnerType) || target == entity.Internal && revision == 0 {
			return entity.ErrInput
		}
		if current.Version != version {
			if current.Version == version+1 && result.Visibility == target {
				row, err := tx.Get(receipt)
				if err == nil {
					data := row.Data()
					if data["action"] == "visibility_changed" && data["actorUserId"] == actor && data["visibility"] == string(target) {
						return nil
					}
				} else if status.Code(err) != codes.NotFound {
					return err
				}
			}
			return entity.ErrConflict
		}
		if result.Visibility == target && current.Visibility == target {
			return nil
		}
		if target != entity.Internal {
			revision = 0
		}
		previous := result.Visibility
		now := time.Now().UTC()
		if err := tx.Update(ref, []firestore.Update{
			{Path: "visibility", Value: target}, {Path: "enterpriseLinkRevision", Value: revision}, {Path: "version", Value: version + 1}, {Path: "updatedAt", Value: now},
		}); err != nil {
			return err
		}
		result.Visibility, result.Version = target, version+1
		return tx.Create(receipt, map[string]any{
			"action": "visibility_changed", "actorUserId": actor, "ownerType": current.OwnerType,
			"ownerId": current.OwnerID, "repositoryId": id, "previousVisibility": previous,
			"visibility": target, "version": version + 1, "at": firestore.ServerTimestamp,
		})
	})
	return result, err
}
