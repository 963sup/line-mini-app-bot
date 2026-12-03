package firestore

import (
	"context"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	entity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

func (s *Store) SetArchive(ctx context.Context, actor, id string, change entity.ArchiveChange) (result entity.Repository, err error) {
	if !entity.ValidID(id) || change.Version < 1 {
		return result, entity.ErrInput
	}
	if !s.ready() {
		return result, entity.ErrUnavailable
	}
	change.Reason = strings.TrimSpace(change.Reason)
	ref := s.repositoryRef(id)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(ref))
		if err != nil {
			return err
		}
		owners, perm, err := s.repositoryPermissions(tx, current, actor)
		if err != nil {
			return err
		}
		if len(owners) == 0 || !perm.Allows(auth.ChangeRepositoryArchive) {
			return entity.ErrNotFound
		}
		result = current
		result.ViewerPermissions = perm
		action := "unarchived"
		if change.Archived {
			action = "archived"
		}
		alreadyArchived := current.Status == "ARCHIVED"
		if current.Version == change.Version+1 && alreadyArchived == change.Archived && current.ArchiveReason == change.Reason && change.FullName == current.OwnerID+"/"+current.Slug {
			prior, err := tx.Get(ref.Collection("changes").Doc(strconv.FormatInt(current.Version, 10)))
			if err != nil {
				return err
			}
			if prior.Data()["action"] == action && prior.Data()["actorUserId"] == actor {
				return nil
			}
			return entity.ErrConflict
		}
		next, err := current.Archive(change, time.Now().UTC())
		if err != nil {
			return err
		}
		if next.Version == current.Version {
			return nil
		}
		_, permissions, err := s.repositoryPermissions(tx, next, actor)
		if err != nil {
			return err
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "status", Value: next.Status}, {Path: "archiveReason", Value: next.ArchiveReason}, {Path: "version", Value: next.Version}, {Path: "updatedAt", Value: next.UpdatedAt}}); err != nil {
			return err
		}
		result = next
		result.ViewerPermissions = permissions
		return tx.Create(ref.Collection("changes").Doc(strconv.FormatInt(next.Version, 10)), map[string]any{
			"action": action, "actorUserId": actor, "ownerType": current.OwnerType, "ownerId": current.OwnerID, "repositoryId": id, "previousStatus": current.Status, "status": next.Status, "reason": next.ArchiveReason, "version": next.Version, "at": firestore.ServerTimestamp,
		})
	})
	return result, err
}
