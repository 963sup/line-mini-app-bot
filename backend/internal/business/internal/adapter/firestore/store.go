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

type Document struct {
	GroupID           string `firestore:"groupId"`
	TeamID            string `firestore:"teamId"`
	LineDisconnected  bool   `firestore:"lineDisconnected"`
	LineEventID       string `firestore:"lineEventId"`
	MembershipVersion int64  `firestore:"membershipVersion"`
	InitialMaintainer string `firestore:"initialMaintainerUserId"`
	Status            string `firestore:"status"`
	Disabled          bool   `firestore:"disabled"`
	Name              string `firestore:"name"`
	Enterprise        string `firestore:"enterpriseId"`
	Scope             string `firestore:"managementScope"`
	Manager           string `firestore:"managementId"`
}

func Read(tx *firestore.Transaction, ref *firestore.DocumentRef) (Document, error) {
	snap, e := tx.Get(ref)
	if e != nil {
		return Document{}, e
	}
	var d Document
	e = snap.DataTo(&d)
	return d, e
}
