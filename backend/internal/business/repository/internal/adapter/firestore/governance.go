package firestore

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/firestore"

	authroles "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"

	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Store) requireManager(tx *firestore.Transaction, actor string, r repositoryentity.Repository) error {
	owners, permissions, err := s.repositoryPermissions(tx, r, actor)
	if err != nil {
		return err
	}
	if r.Status != "ACTIVE" || len(owners) == 0 || !permissions.Allows(authroles.ManageRepositoryAccess) {
		return repositoryentity.ErrNotFound
	}
	return nil
}

func (s *Store) CreateRepository(ctx context.Context, actor, id, name string, kind repositoryentity.OwnerType, owner, slug string) error {
	name = strings.TrimSpace(name)
	if !repositoryentity.ValidID(id) || !repositoryentity.ValidTypedOwner(kind, owner) || !repositoryentity.ValidName(name) || !repositoryentity.ValidSlug(slug) {
		return repositoryentity.ErrInput
	}
	if !s.ready() {
		return repositoryentity.ErrUnavailable
	}
	ref := s.repositoryRef(id)
	receipt := ref.Collection("changes").Doc("1")
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		owners, err := s.formalOwners(tx, repositoryentity.Repository{OwnerType: kind, OwnerID: owner})
		if err != nil {
			return err
		}
		if actor == "" || !slices.Contains(owners, actor) {
			return repositoryentity.ErrNotFound
		}
		current, err := decode(tx.Get(ref))
		if err == nil {
			if current.OwnerType != kind || current.OwnerID != owner {
				return repositoryentity.ErrConflict
			}
			if current.Status == "ACTIVE" {
				prior, err := tx.Get(receipt)
				if err != nil && status.Code(err) != codes.NotFound {
					return err
				}
				if err == nil {
					data := prior.Data()
					if data["action"] == "created" && data["actorUserId"] == actor && data["name"] == name && data["slug"] == slug {
						return nil
					}
				}
			}
			return repositoryentity.ErrConflict
		}
		if err != repositoryentity.ErrNotFound {
			return err
		}
		claim := s.repositorySlugRef(kind, owner, slug)
		if _, err := tx.Get(claim); err == nil {
			return repositoryentity.ErrSlugTaken
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		if err := tx.Create(claim, map[string]string{"repositoryId": id}); err != nil {
			return err
		}
		now := time.Now().UTC()
		d := document{ID: id, OwnerType: string(kind), OwnerID: owner, Name: name, Slug: slug, Status: "ACTIVE", Visibility: repositoryentity.Private, Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := tx.Create(ref, d); err != nil {
			return err
		}
		if err := tx.Create(receipt, map[string]any{"action": "created", "actorUserId": actor, "ownerType": string(kind), "ownerId": owner, "name": name, "slug": slug, "at": firestore.ServerTimestamp, "version": int64(1)}); err != nil {
			return err
		}
		candidate := s.channel().Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(actor))).Collection("repositories").Doc(id)
		return tx.Set(candidate, map[string]any{"repositoryId": id})
	})
}

func (s *Store) RenameRepository(ctx context.Context, actor, id, name, slug string, version int64) (result repositoryentity.Repository, err error) {
	if !repositoryentity.ValidID(id) {
		return result, repositoryentity.ErrNotFound
	}
	if !s.ready() {
		return result, repositoryentity.ErrUnavailable
	}
	ref := s.repositoryRef(id)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(ref))
		if err != nil {
			return err
		}
		if err := s.requireManager(tx, actor, current); err != nil {
			return err
		}
		name = strings.TrimSpace(name)
		if version > 0 && current.Version-1 == version && current.Name == name && current.Slug == slug {
			receipt, err := tx.Get(ref.Collection("changes").Doc(strconv.FormatInt(current.Version, 10)))
			if err == nil && receipt.Data()["action"] == "renamed" && receipt.Data()["actorUserId"] == actor &&
				receipt.Data()["name"] == name && receipt.Data()["slug"] == slug {
				result = current
				result.ViewerPermissions = authroles.RoleAdmin.Permissions()
				return nil
			}
			if err != nil && status.Code(err) != codes.NotFound {
				return err
			}
		}
		updated, err := current.Rename(version, name, slug, time.Now().UTC())
		if err != nil {
			return err
		}
		updated.ViewerPermissions = authroles.RoleAdmin.Permissions()
		result = updated
		if updated.Version == current.Version {
			return nil
		}
		if current.Slug != updated.Slug {
			next := s.repositorySlugRef(current.OwnerType, current.OwnerID, updated.Slug)
			claim, err := tx.Get(next)
			if err == nil && (claim.Data()["repositoryId"] != current.ID || claim.Data()["alias"] != true) {
				return repositoryentity.ErrSlugTaken
			}
			if err != nil && status.Code(err) != codes.NotFound {
				return err
			}
			old := s.repositorySlugRef(current.OwnerType, current.OwnerID, current.Slug)
			prior, err := tx.Get(old)
			if err != nil {
				return err
			}
			if prior.Data()["repositoryId"] != current.ID || prior.Data()["alias"] == true {
				return repositoryentity.ErrUnavailable
			}
			if err := tx.Set(next, map[string]any{"repositoryId": current.ID}); err != nil {
				return err
			}
			if err := tx.Update(old, []firestore.Update{{Path: "alias", Value: true}}); err != nil {
				return err
			}
		}
		if err := tx.Update(ref, []firestore.Update{
			{Path: "name", Value: updated.Name}, {Path: "slug", Value: updated.Slug},
			{Path: "version", Value: updated.Version}, {Path: "updatedAt", Value: updated.UpdatedAt},
		}); err != nil {
			return err
		}
		return tx.Create(ref.Collection("changes").Doc(strconv.FormatInt(updated.Version, 10)), map[string]any{
			"action": "renamed", "actorUserId": actor, "previousSlug": current.Slug,
			"slug": updated.Slug, "name": updated.Name, "at": firestore.ServerTimestamp, "version": updated.Version,
		})
	})
	return result, err
}

func (s *Store) repositorySlugRef(kind repositoryentity.OwnerType, owner, slug string) *firestore.DocumentRef {
	key := firestorekey.Digest([]byte(string(kind) + "/" + owner + "/" + slug))
	return s.channel().Collection("repositorySlugs").Doc(key)
}

func (s *Store) ResolveRepository(ctx context.Context, actor string, kind repositoryentity.OwnerType, owner, slug string) (result repositoryentity.Repository, err error) {
	if !identity.ValidUserID(actor) || !repositoryentity.ValidTypedOwner(kind, owner) || !repositoryentity.ValidSlug(slug) {
		return result, repositoryentity.ErrNotFound
	}
	if !s.ready() {
		return result, repositoryentity.ErrUnavailable
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result, err = s.resolveVisibleRepository(tx, actor, kind, owner, slug, authroles.ViewRepository)
		return err
	}, firestore.ReadOnly)
	return result, err
}

func (s *Store) resolveVisibleRepository(tx *firestore.Transaction, actor string, kind repositoryentity.OwnerType, owner, slug string, permission authroles.RepositoryPermission) (repositoryentity.Repository, error) {
	var empty repositoryentity.Repository
	snapshot, err := tx.Get(s.repositorySlugRef(kind, owner, slug))
	if status.Code(err) == codes.NotFound {
		return empty, repositoryentity.ErrNotFound
	}
	if err != nil {
		return empty, err
	}
	claim := snapshot.Data()
	id, ok := claim["repositoryId"].(string)
	if !ok || !repositoryentity.ValidID(id) {
		return empty, repositoryentity.ErrUnavailable
	}
	current, err := decode(tx.Get(s.repositoryRef(id)))
	if err != nil {
		return empty, err
	}
	if current.OwnerType != kind || current.OwnerID != owner ||
		(current.Slug != slug && claim["alias"] != true) {
		return empty, repositoryentity.ErrNotFound
	}
	return s.authorizeVisible(tx, current, actor, permission, false)
}

func (s *Store) ChangeLineBinding(ctx context.Context, actor, id, group, request string, linked bool, verifiedUser string) error {
	parsed, err := uuid.Parse(request)
	if err != nil || parsed == uuid.Nil || parsed.String() != request || !repositoryentity.ValidID(id) || !lineid.ValidGroup(group) {
		return repositoryentity.ErrInput
	}
	ref := s.repositoryRef(id)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		resource, err := tx.Get(ref)
		current, err := decode(resource, err)
		if err != nil {
			return err
		}
		if err := s.requireManager(tx, actor, current); err != nil {
			return err
		}
		receipt := ref.Collection("lineBindingChanges").Doc(request)
		prior, err := tx.Get(receipt)
		if err == nil {
			data := prior.Data()
			if data["actorUserId"] != actor || data["groupId"] != group || data["linked"] != linked {
				return repositoryentity.ErrConflict
			}
			return nil
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		room := s.lineBindingRef(group)
		snap, err := tx.Get(room)
		if status.Code(err) == codes.NotFound {
			return repositoryentity.ErrNotFound
		}
		if err != nil {
			return err
		}
		var link lineBindingDocument
		if err := snap.DataTo(&link); err != nil {
			return err
		}
		if link.GroupID != group {
			return repositoryentity.ErrNotFound
		}
		var target any = firestore.Delete
		if linked {
			if link.RepositoryID != "" {
				return repositoryentity.ErrConflict
			}
			if link.Status != "ACTIVE" || link.EventID == "" {
				return repositoryentity.ErrNotFound
			}
			others, err := tx.Documents(s.channel().Collection("repositoryLineBindings").Where("repositoryId", "==", id).Limit(1)).GetAll()
			if err != nil {
				return err
			}
			if len(others) > 0 {
				return repositoryentity.ErrConflict
			}
			if s.ConsumeBinding == nil {
				return repositoryentity.ErrUnavailable
			}
			err = s.ConsumeBinding(tx, s.channel(), authroles.Binding{Group: group, Request: request, Actor: actor, Kind: "repository", Target: id}, resource.UpdateTime, verifiedUser)
			if errors.Is(err, authroles.ErrDenied) {
				return repositoryentity.ErrNotFound
			}
			if errors.Is(err, authroles.ErrConflict) {
				return repositoryentity.ErrConflict
			}
			if err != nil {
				return err
			}
			target = id
		} else if link.RepositoryID != id {
			return repositoryentity.ErrConflict
		}
		if err := tx.Update(room, []firestore.Update{{Path: "repositoryId", Value: target}}); err != nil {
			return err
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "version", Value: current.Version + 1}, {Path: "updatedAt", Value: firestore.ServerTimestamp}}); err != nil {
			return err
		}
		return tx.Create(receipt, map[string]any{"actorUserId": actor, "groupId": group, "linked": linked, "roomApprover": verifiedUser, "at": firestore.ServerTimestamp})
	})
}

func (s *Store) GetLineBinding(ctx context.Context, actor, id string) (*string, error) {
	if !repositoryentity.ValidID(id) {
		return nil, repositoryentity.ErrInput
	}
	var group *string
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		group = nil
		repo, err := decode(tx.Get(s.repositoryRef(id)))
		if err != nil {
			return err
		}
		if err := s.requireManager(tx, actor, repo); err != nil {
			return err
		}
		docs, err := tx.Documents(s.channel().Collection("repositoryLineBindings").Where("repositoryId", "==", id).Limit(2)).GetAll()
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return nil
		}
		if len(docs) != 1 {
			return repositoryentity.ErrUnavailable
		}
		var b lineBindingDocument
		if err := docs[0].DataTo(&b); err != nil {
			return err
		}
		if !lineid.ValidGroup(b.GroupID) {
			return repositoryentity.ErrUnavailable
		}
		group = &b.GroupID
		return nil
	})
	return group, err
}

func (s *Store) GroupRepository(ctx context.Context, actor, group string) (string, error) {
	var id string
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(s.lineBindingRef(group))
		if status.Code(err) == codes.NotFound {
			return repositoryentity.ErrNotFound
		}
		if err != nil {
			return err
		}
		var binding lineBindingDocument
		if err := snap.DataTo(&binding); err != nil {
			return err
		}
		if binding.GroupID != group || binding.Status != "ACTIVE" || !repositoryentity.ValidID(binding.RepositoryID) {
			return repositoryentity.ErrNotFound
		}
		repo, err := decode(tx.Get(s.repositoryRef(binding.RepositoryID)))
		if err != nil {
			return err
		}
		if repo.Status != "ACTIVE" {
			return repositoryentity.ErrNotFound
		}
		_, permissions, err := s.repositoryPermissions(tx, repo, actor)
		if err != nil {
			return err
		}
		if !permissions.Allows(authroles.ViewRepository) {
			return repositoryentity.ErrNotFound
		}
		id = repo.ID
		return nil
	})
	return id, err
}
