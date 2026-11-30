package firestore

import (
	"context"

	"cloud.google.com/go/firestore"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RunChannel executes op against the channel root on each transaction attempt.
func RunChannel[T any](ctx context.Context, db *firestore.Client, channel string, notFound error, op func(*firestore.Transaction, *firestore.DocumentRef) (*T, error)) (*T, error) {
	var result *T
	err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		var e error
		result, e = op(tx, db.Collection("channels").Doc(channel))
		return e
	})
	if status.Code(err) == codes.NotFound {
		return nil, notFound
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
