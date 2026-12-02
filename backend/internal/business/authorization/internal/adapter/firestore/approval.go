package authorizationdb

import (
	"context"
	"time"

	"cloud.google.com/go/firestore"
	authorization "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
	DB      *firestore.Client
	Channel string
}
type proposal struct {
	Kind         string    `firestore:"kind"`
	Target       string    `firestore:"target"`
	Requester    string    `firestore:"requester"`
	Approver     string    `firestore:"approver"`
	GrantVersion time.Time `firestore:"grantVersion"`
	Created      time.Time `firestore:"created"`
}

func grantRef(root *firestore.DocumentRef, group string) *firestore.DocumentRef {
	return root.Collection("lineGroupSetupOperators").Doc(group)
}

func (s Store) Record(ctx context.Context, b authorization.Binding, action string) error {
	if !lineid.ValidGroup(b.Group) || !b.Valid(action) {
		return authorization.ErrInvalid
	}
	grant := grantRef(s.DB.Collection("channels").Doc(s.Channel), b.Group)
	ref := grant.Collection("bindingRequests").Doc(b.Request)
	return s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			if action != "request" {
				return authorization.ErrDenied
			}
			return tx.Create(ref, map[string]any{"kind": b.Kind, "target": b.Target, "requester": b.Actor, "created": firestore.ServerTimestamp})
		}
		if err != nil {
			return err
		}
		var p proposal
		if err := snap.DataTo(&p); err != nil {
			return err
		}
		var operator string
		var revision time.Time
		if action == "approve" {
			nomination, err := tx.Get(grant)
			if status.Code(err) == codes.NotFound {
				return authorization.ErrDenied
			}
			if err != nil {
				return err
			}
			operator, _ = nomination.Data()["userId"].(string)
			revision = nomination.UpdateTime
		}
		write, err := authorizationdomain.Consent(p).RecordApproval(b, action, operator, revision, time.Now())
		if err != nil || !write {
			return err
		}
		return tx.Update(ref, []firestore.Update{{Path: "approver", Value: b.Actor}, {Path: "grantVersion", Value: revision}})
	})
}

// bindingSigner returns the current nominated room operator. Delegated consent is bound
// to the nomination revision, the request and the unchanged target resource.
func bindingSigner(tx *firestore.Transaction, root *firestore.DocumentRef, b authorization.Binding, resourceUpdated time.Time) (string, error) {
	grant := grantRef(root, b.Group)
	nomination, err := tx.Get(grant)
	if status.Code(err) == codes.NotFound {
		return "", authorization.ErrDenied
	}
	if err != nil {
		return "", err
	}
	signer, _ := nomination.Data()["userId"].(string)
	if !authorization.ValidUUID(signer) {
		return "", authorization.ErrDenied
	}
	if signer == b.Actor {
		return b.Actor, nil
	}
	snap, err := tx.Get(grant.Collection("bindingRequests").Doc(b.Request))
	if status.Code(err) == codes.NotFound {
		return "", authorization.ErrDenied
	}
	if err != nil {
		return "", err
	}
	var p proposal
	if err := snap.DataTo(&p); err != nil {
		return "", err
	}
	if err := authorizationdomain.Consent(p).CheckDelegation(signer, b.Kind, b.Target, nomination.UpdateTime, resourceUpdated, time.Now()); err != nil {
		return "", err
	}
	return signer, nil
}

// ConsumeBinding spends the nomination in the resource owner's transaction after
// the application has verified the current LINE membership of the actual signer.
func ConsumeBinding(tx *firestore.Transaction, root *firestore.DocumentRef, b authorization.Binding, updated time.Time, verified string) error {
	signer, err := bindingSigner(tx, root, b, updated)
	if err != nil {
		return err
	}
	if signer != verified {
		return &authorization.GroupMembershipCheckRequired{SignerID: signer}
	}
	return tx.Delete(grantRef(root, b.Group))
}

// DirectNomination reserves the read in the activation transaction. The caller
// consumes it only after all remaining authority reads in that attempt.
func DirectNomination(tx *firestore.Transaction, root *firestore.DocumentRef, group, actor string) (func() error, error) {
	ref := grantRef(root, group)
	doc, err := tx.Get(ref)
	if status.Code(err) == codes.NotFound {
		return nil, authorization.ErrDenied
	}
	if err != nil {
		return nil, err
	}
	if doc.Data()["userId"] != actor {
		return nil, authorization.ErrDenied
	}
	return func() error { return tx.Delete(ref) }, nil
}
