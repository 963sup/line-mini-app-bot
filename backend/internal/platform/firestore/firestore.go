// Package firestore provides shared client, transaction and RPC error handling.
package firestore

import (
	"context"
	"errors"

	"cloud.google.com/go/firestore"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// NewClient opens the requested database. The caller owns the client and closes it.
func NewClient(ctx context.Context, projectID, databaseID string) (*firestore.Client, error) {
	if databaseID == "" {
		databaseID = "(default)"
	}
	return firestore.NewClientWithDatabase(ctx, projectID, databaseID)
}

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

// NormalizeContextError preserves errors that already report Go cancellation.
func NormalizeContextError(err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	switch status.Code(err) {
	case codes.Canceled:
		return context.Canceled
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	default:
		return err
	}
}
