package command

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"time"

	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/application/port"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/event"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func ValidCreationKey(key string) bool { return creationKey.MatchString(key) }

func Create(ctx context.Context, store objectport.Store, r repositorydto.ContentScope, actor string, key string, c objectentity.Content) (objectentity.Object, error) {
	c, e := objectentity.NormalizeCreation(c)
	if e != nil || !creationKey.MatchString(key) {
		return objectentity.Object{}, objectentity.ErrInput
	}
	return store.Create(ctx, r, actor, key, c)
}

func Update(ctx context.Context, store objectport.Store, r repositorydto.ContentScope, actor string, id string, u objectentity.Update) (objectentity.Object, error) {
	if !repositoryentity.ValidID(id) {
		return objectentity.Object{}, objectentity.ErrNotFound
	}
	return store.Update(ctx, r, actor, id, u)
}

// DeliverQuantityEvents leaves unconfirmed publications pending for the next run.
func DeliverQuantityEvents(ctx context.Context, store objectport.QuantityEvents, publish func(context.Context, string, event.Revision) error) error {
	pending, err := store.PendingQuantityEvents(ctx)
	if err != nil {
		return err
	}
	var firstErr error
	for _, item := range pending {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := store.MarkQuantityEventAttempt(ctx, item.ID); err != nil {
			return err
		}
		attempt, cancel := context.WithTimeout(ctx, 8*time.Second)
		err := errors.New("invalid stored quantity revision")
		if item.Revision.Version > 0 && item.Revision.RepositoryID != "" && item.Revision.ObjectID != "" {
			err = publish(attempt, item.ID, item.Revision)
		}
		if err == nil {
			err = store.AcknowledgeQuantityEvent(attempt, item.ID)
		}
		cancel()
		if err != nil {
			slog.WarnContext(ctx, "quantity event pending", "event_id", item.ID, "version", item.Revision.Version)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}
