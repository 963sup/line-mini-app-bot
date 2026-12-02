package firestore

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"cloud.google.com/go/firestore"

	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"

	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Store) requireManager(tx *firestore.Transaction, actor string, r repositoryentity.Repository) error {
	_, role, err := s.repositoryRole(tx, r, actor)
	if err != nil {
		return err
	}
	if r.Status != "ACTIVE" || !role.Allows(authorizationdomain.ManageRepositoryAccess) {
		return repositoryentity.ErrNotFound
	}
	return nil
}

func (s *Store) CreateRepository(ctx context.Context, actor, id, name string, kind repositoryentity.OwnerType, owner string) error {
	name = strings.TrimSpace(name)
	if !repositoryentity.ValidID(id) || !repositoryentity.ValidTypedOwner(kind, owner) || name == "" || utf8.RuneCountInString(name) > 120 {
		return repositoryentity.ErrInput
	}
	ref := s.repositoryRef(id)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		now := time.Now().UTC()
		d := document{ID: id, OwnerType: string(kind), OwnerID: owner, Name: name, Status: "ACTIVE", Version: 1, CreatedAt: now, UpdatedAt: now}
		creator := owner
		if kind == repositoryentity.OwnerOrganization {
			if s.FormalOwner == nil {
				return repositoryentity.ErrUnavailable
			}
			var err error
			creator, err = s.FormalOwner(tx, s.channel(), owner)
			if err != nil {
				return err
			}
		}
		if actor == "" || actor != creator {
			return repositoryentity.ErrNotFound
		}
		current, err := decode(tx.Get(ref))
		if err == nil {
			if current.OwnerType != kind || current.OwnerID != owner || current.Name != name {
				return repositoryentity.ErrConflict
			}
			return nil
		}
		if err != repositoryentity.ErrNotFound {
			return err
		}
		if err := tx.Create(ref, d); err != nil {
			return err
		}
		if err := tx.Create(ref.Collection("changes").Doc("1"), map[string]any{"action": "created", "actorUserId": actor, "ownerType": string(kind), "ownerId": owner, "at": firestore.ServerTimestamp, "version": int64(1)}); err != nil {
			return err
		}
		candidate := s.channel().Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(actor))).Collection("repositories").Doc(id)
		return tx.Set(candidate, map[string]any{"repositoryId": id})
	})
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
			err = s.ConsumeBinding(tx, s.channel(), authorizationdomain.Binding{Group: group, Request: request, Actor: actor, Kind: "repository", Target: id}, resource.UpdateTime, verifiedUser)
			if errors.Is(err, authorizationdomain.ErrDenied) {
				return repositoryentity.ErrNotFound
			}
			if errors.Is(err, authorizationdomain.ErrConflict) {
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
		_, role, err := s.repositoryRole(tx, repo, actor)
		if err != nil {
			return err
		}
		if !role.Allows(authorizationdomain.ViewRepository) {
			return repositoryentity.ErrNotFound
		}
		id = repo.ID
		return nil
	})
	return id, err
}
