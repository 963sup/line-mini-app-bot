package authorizationdb

import (
	"context"
	"errors"
	"time"

	"cloud.google.com/go/firestore"
	authorization "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s Store) InspectOperator(ctx context.Context, group string) (string, string, error) {
	if !lineid.ValidGroup(group) {
		return "", "", authorization.ErrInvalid
	}
	doc, err := grantRef(s.DB.Collection("channels").Doc(s.Channel), group).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return "none", "", nil
	}
	if err != nil {
		return "", "", err
	}
	user, _ := doc.Data()["userId"].(string)
	return doc.UpdateTime.UTC().Format(time.RFC3339Nano), user, nil
}

func (s Store) ChangeOperator(ctx context.Context, group string, c authorizationdomain.OperatorChange) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if !lineid.ValidGroup(group) {
		return authorization.ErrInvalid
	}
	grant := grantRef(s.DB.Collection("channels").Doc(s.Channel), group)
	audit := grant.Collection("operatorChanges").Doc(c.Request)
	return s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		prior, err := tx.Get(audit)
		if err == nil {
			d := prior.Data()
			if d["action"] == c.Action && d["userId"] == c.User && d["expected"] == c.Expected && d["ticket"] == c.Ticket {
				return nil
			}
			return errors.New("request ID already used with different arguments")
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		doc, err := tx.Get(grant)
		version, before := "none", ""
		if err == nil {
			version = doc.UpdateTime.UTC().Format(time.RFC3339Nano)
			before, _ = doc.Data()["userId"].(string)
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		if err := c.CheckRevision(version); err != nil {
			return err
		}
		if c.Action == "revoke" {
			err = tx.Delete(grant)
		} else {
			err = tx.Set(grant, map[string]any{"userId": c.User, "requestId": c.Request})
		}
		if err != nil {
			return err
		}
		return tx.Create(audit, map[string]any{"action": c.Action, "userId": c.User, "previousUserId": before, "expected": c.Expected, "ticket": c.Ticket, "at": firestore.ServerTimestamp})
	})
}
