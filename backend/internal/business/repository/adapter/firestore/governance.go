package firestore

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	db "cloud.google.com/go/firestore"
	repositoryapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	entity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Store) requireManager(tx *db.Transaction, actor string, r entity.Repository) error {
	ok, err := repositoryapp.CanManage(actor, r, func(id string) (string, error) {
		if s.FormalOwner == nil {
			return "", entity.ErrUnavailable
		}
		return s.FormalOwner(tx, s.channel(), id)
	})
	if err != nil {
		return err
	}
	if !ok {
		return entity.ErrNotFound
	}
	return nil
}

func (s *Store) CreateRepository(ctx context.Context, actor, id, name string, kind entity.OwnerType, owner string) error {
	name = strings.TrimSpace(name)
	if !entity.ValidID(id) || !entity.ValidTypedOwner(kind, owner) || name == "" || utf8.RuneCountInString(name) > 120 {
		return entity.ErrInput
	}
	ref := s.repositoryRef(id)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
		now := time.Now().UTC()
		d := document{ID: id, OwnerType: string(kind), OwnerID: owner, Name: name, Status: "ACTIVE", Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := s.requireManager(tx, actor, d.model()); err != nil {
			return err
		}
		current, err := decode(tx.Get(ref))
		if err == nil {
			if current.OwnerType != kind || current.OwnerID != owner || current.Name != name {
				return entity.ErrConflict
			}
			return nil
		}
		if err != entity.ErrNotFound {
			return err
		}
		if err := tx.Create(ref, d); err != nil {
			return err
		}
		candidate := s.channel().Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(actor))).Collection("repositories").Doc(id)
		return tx.Set(candidate, map[string]any{"repositoryId": id})
	})
}

func (s *Store) ChangeLineBinding(ctx context.Context, actor, id, group, request string, linked, verified bool) error {
	parsed, err := uuid.Parse(request)
	if err != nil || parsed == uuid.Nil || parsed.String() != request || !entity.ValidID(id) || !lineid.ValidGroup(group) {
		return entity.ErrInput
	}
	ref := s.repositoryRef(id)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
		current, err := decode(tx.Get(ref))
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
				return entity.ErrConflict
			}
			return nil
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		room := s.lineBindingRef(group)
		snap, err := tx.Get(room)
		if status.Code(err) == codes.NotFound {
			return entity.ErrNotFound
		}
		if err != nil {
			return err
		}
		var link lineBindingDocument
		if err := snap.DataTo(&link); err != nil {
			return err
		}
		if link.GroupID != group {
			return entity.ErrNotFound
		}
		var target any = db.Delete
		if linked {
			if link.RepositoryID != "" {
				return entity.ErrConflict
			}
			if link.Status != "ACTIVE" || link.EventID == "" {
				return entity.ErrNotFound
			}
			others, err := tx.Documents(s.channel().Collection("repositoryLineBindings").Where("repositoryId", "==", id).Limit(1)).GetAll()
			if err != nil {
				return err
			}
			if len(others) > 0 {
				return entity.ErrConflict
			}
			nomination := s.channel().Collection("lineGroupSetupOperators").Doc(group)
			grant, err := tx.Get(nomination)
			if status.Code(err) == codes.NotFound {
				return entity.ErrNotFound
			}
			if err != nil {
				return err
			}
			if grant.Data()["userId"] != actor {
				return entity.ErrNotFound
			}
			if !verified {
				return entity.ErrGroupVerificationRequired
			}
			if err := tx.Delete(nomination); err != nil {
				return err
			}
			target = id
		} else if link.RepositoryID != id {
			return entity.ErrConflict
		}
		if err := tx.Update(room, []db.Update{{Path: "repositoryId", Value: target}}); err != nil {
			return err
		}
		if err := tx.Update(ref, []db.Update{{Path: "version", Value: current.Version + 1}, {Path: "updatedAt", Value: db.ServerTimestamp}}); err != nil {
			return err
		}
		return tx.Create(receipt, map[string]any{"actorUserId": actor, "groupId": group, "linked": linked, "at": db.ServerTimestamp})
	})
}
