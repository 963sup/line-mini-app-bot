package firestore

import (
	"context"
	"slices"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	dto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	entity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Check ownership independently of read access so recovery can authorize a deleted resource.
func (s *Store) requireFormalOwner(tx *firestore.Transaction, current entity.Repository, actor string) error {
	owners, err := s.formalOwners(tx, current)
	if err != nil {
		return err
	}
	if !slices.Contains(owners, actor) {
		return entity.ErrNotFound
	}
	if s.ActiveAccount == nil {
		return entity.ErrUnavailable
	}
	active, err := s.ActiveAccount(tx, actor)
	if err == nil && !active {
		return entity.ErrNotFound
	}
	return err
}

func (s *Store) DeleteRepository(ctx context.Context, actor, id, fullName string, version int64) error {
	if !entity.ValidID(id) || version < 1 {
		return entity.ErrInput
	}
	if !s.ready() {
		return entity.ErrUnavailable
	}
	ref := s.repositoryRef(id)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(ref))
		if err != nil {
			return err
		}
		if err = s.requireFormalOwner(tx, current, actor); err != nil {
			return err
		}
		receipt := ref.Collection("changes").Doc(strconv.FormatInt(version+1, 10))
		if current.Status == "DELETED" && current.Version == version+1 && fullName == current.OwnerID+"/"+current.Slug {
			prior, err := tx.Get(receipt)
			if err != nil {
				return err
			}
			if prior.Data()["action"] == "deleted" && prior.Data()["actorUserId"] == actor {
				return nil
			}
			return entity.ErrConflict
		}
		next, err := current.Delete(version, fullName, time.Now().UTC())
		if err != nil {
			return err
		}
		claim := s.repositorySlugRef(current.OwnerType, current.OwnerID, current.Slug)
		name, err := tx.Get(claim)
		if err != nil {
			return err
		}
		if name.Data()["repositoryId"] != id || name.Data()["alias"] == true {
			return entity.ErrConflict
		}
		people, err := tx.Documents(ref.Collection("collaborations").Query).GetAll()
		if err != nil {
			return err
		}
		teams, err := tx.Documents(ref.Collection("teamGrants").Query).GetAll()
		if err != nil {
			return err
		}
		rooms, err := tx.Documents(s.channel().Collection("repositoryLineBindings").Where("repositoryId", "==", id)).GetAll()
		if err != nil {
			return err
		}
		for _, row := range append(people, teams...) {
			if err := tx.Delete(row.Ref); err != nil {
				return err
			}
		}
		for _, room := range rooms {
			if err := tx.Update(room.Ref, []firestore.Update{{Path: "repositoryId", Value: firestore.Delete}}); err != nil {
				return err
			}
		}
		if err := tx.Delete(claim); err != nil {
			return err
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "status", Value: next.Status}, {Path: "previousStatus", Value: next.PreviousStatus}, {Path: "deletedAt", Value: next.DeletedAt}, {Path: "restoreUntil", Value: next.RestoreUntil}, {Path: "visibility", Value: next.Visibility}, {Path: "enterpriseLinkRevision", Value: firestore.Delete}, {Path: "version", Value: next.Version}, {Path: "updatedAt", Value: next.UpdatedAt}}); err != nil {
			return err
		}
		return tx.Create(receipt, map[string]any{"action": "deleted", "actorUserId": actor, "ownerType": current.OwnerType, "ownerId": current.OwnerID, "repositoryId": id, "previousStatus": current.Status, "status": next.Status, "version": next.Version, "at": firestore.ServerTimestamp})
	})
}

func (s *Store) RestoreRepository(ctx context.Context, actor, id, slug string, version int64) (entity.Repository, error) {
	var result entity.Repository
	if !entity.ValidID(id) || version < 1 || !entity.ValidSlug(slug) {
		return result, entity.ErrInput
	}
	if !s.ready() {
		return result, entity.ErrUnavailable
	}
	ref := s.repositoryRef(id)
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(ref))
		if err != nil {
			return err
		}
		if err = s.requireFormalOwner(tx, current, actor); err != nil {
			return err
		}
		receipt := ref.Collection("changes").Doc(strconv.FormatInt(version+1, 10))
		if current.ReadableState() && current.Version == version+1 && current.Slug == slug {
			prior, err := tx.Get(receipt)
			if err != nil {
				return err
			}
			if prior.Data()["action"] == "restored" && prior.Data()["actorUserId"] == actor {
				result = current
				return nil
			}
			return entity.ErrConflict
		}
		next, err := current.Restore(version, slug, time.Now().UTC())
		if err != nil {
			return err
		}
		claim := s.repositorySlugRef(current.OwnerType, current.OwnerID, slug)
		name, err := tx.Get(claim)
		if err == nil && (name.Data()["repositoryId"] != id || name.Data()["alias"] != true) {
			return entity.ErrSlugTaken
		}
		if err != nil && status.Code(err) != codes.NotFound {
			return err
		}
		if current.Slug != slug {
			previous := s.repositorySlugRef(current.OwnerType, current.OwnerID, current.Slug)
			_, err := tx.Get(previous)
			if status.Code(err) == codes.NotFound {
				if err := tx.Create(previous, map[string]any{"repositoryId": id, "alias": true}); err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
		}
		if err := tx.Set(claim, map[string]string{"repositoryId": id}); err != nil {
			return err
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "status", Value: next.Status}, {Path: "slug", Value: next.Slug}, {Path: "previousStatus", Value: firestore.Delete}, {Path: "deletedAt", Value: firestore.Delete}, {Path: "restoreUntil", Value: firestore.Delete}, {Path: "visibility", Value: next.Visibility}, {Path: "version", Value: next.Version}, {Path: "updatedAt", Value: next.UpdatedAt}}); err != nil {
			return err
		}
		result = next
		return tx.Create(receipt, map[string]any{"action": "restored", "actorUserId": actor, "ownerType": current.OwnerType, "ownerId": current.OwnerID, "repositoryId": id, "previousStatus": current.Status, "status": next.Status, "slug": slug, "version": next.Version, "at": firestore.ServerTimestamp})
	})
	return result, err
}

func (s *Store) ListDeletedRepositories(ctx context.Context, actor string, kind entity.OwnerType, owner, cursor string) (dto.Page, error) {
	var page dto.Page
	if !entity.ValidTypedOwner(kind, owner) {
		return page, entity.ErrNotFound
	}
	if !s.ready() {
		return page, entity.ErrUnavailable
	}
	scope := []string{s.ChannelID, actor, string(kind), owner, "deleted-repositories"}
	q := s.channel().Collection("repositories").Where("ownerType", "==", string(kind)).Where("ownerId", "==", owner).Where("status", "==", "DELETED").OrderBy(firestore.DocumentID, firestore.Asc)
	if cursor != "" {
		after, ok := firestorekey.DecodeCursor(cursor, scope)
		if !ok || !entity.ValidID(after) {
			return page, entity.ErrCursor
		}
		q = q.StartAfter(after)
	}
	const size = 30
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requireFormalOwner(tx, entity.Repository{OwnerType: kind, OwnerID: owner}, actor); err != nil {
			return err
		}
		rows, err := tx.Documents(q.Limit(size + 1)).GetAll()
		if err != nil {
			return err
		}
		page = dto.Page{}
		if len(rows) > size {
			page.NextCursor = firestorekey.EncodeCursor(scope, rows[size-1].Ref.ID)
			rows = rows[:size]
		}
		now := time.Now().UTC()
		for _, row := range rows {
			r, err := decode(row, nil)
			if err != nil {
				return err
			}
			if now.Before(r.RestoreUntil) {
				page.Items = append(page.Items, r)
			}
		}
		return nil
	}, firestore.ReadOnly)
	return page, err
}
