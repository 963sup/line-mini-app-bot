package orgstore

import (
	"context"

	"cloud.google.com/go/firestore"
	organizationDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Run[T any](ctx context.Context, db *firestore.Client, channel string, op func(*firestore.Transaction, *firestore.DocumentRef) (*T, error)) (*T, error) {
	var result *T
	err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		var e error
		result, e = op(tx, db.Collection("channels").Doc(channel))
		return e
	})
	if status.Code(err) == codes.NotFound {
		return nil, organizationDomainEntity.ErrNotFound
	}
	return result, err
}

// Read decodes a transaction snapshot into the caller's persistence projection.
func Read[T any](tx *firestore.Transaction, ref *firestore.DocumentRef) (T, error) {
	var value T
	snap, err := tx.Get(ref)
	if err != nil {
		return value, err
	}
	err = snap.DataTo(&value)
	return value, err
}
