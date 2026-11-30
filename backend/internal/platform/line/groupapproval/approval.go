// Package groupapproval records one room's consent to link one specific resource.
package groupapproval

import (
	"context"
	"errors"
	"regexp"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrInvalid = errors.New("invalid group binding request")
var ErrDenied = errors.New("group binding approval unavailable")
var ErrConflict = errors.New("group binding request expired or changed")
var repositoryID = regexp.MustCompile("^[a-f0-9]{32}$")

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

func validUUID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id != uuid.Nil && id.String() == s
}
func grantRef(root *firestore.DocumentRef, group string) *firestore.DocumentRef {
	return root.Collection("lineGroupSetupOperators").Doc(group)
}
func (s Store) Record(ctx context.Context, group, id, actor, kind, target, action string) error {
	if !lineid.ValidGroup(group) || !lineid.ValidUser(actor) || !validUUID(id) || (action != "request" && action != "approve") {
		return ErrInvalid
	}
	switch kind {
	case "team":
		if !validUUID(target) {
			return ErrInvalid
		}
	case "repository":
		if !repositoryID.MatchString(target) {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	grant := grantRef(s.DB.Collection("channels").Doc(s.Channel), group)
	ref := grant.Collection("bindingRequests").Doc(id)
	return s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			if action != "request" {
				return ErrDenied
			}
			return tx.Create(ref, map[string]any{"kind": kind, "target": target, "requester": actor, "created": firestore.ServerTimestamp})
		}
		if err != nil {
			return err
		}
		var p proposal
		if err := snap.DataTo(&p); err != nil {
			return err
		}
		if action == "request" && actor != p.Requester {
			return ErrDenied
		}
		var nomination *firestore.DocumentSnapshot
		if action == "approve" {
			nomination, err = tx.Get(grant)
			if status.Code(err) == codes.NotFound {
				return ErrDenied
			}
			if err != nil {
				return err
			}
			if nomination.Data()["userId"] != actor {
				return ErrDenied
			}
		}
		if p.Kind != kind || p.Target != target || time.Since(p.Created) >= 24*time.Hour {
			return ErrConflict
		}
		if action == "request" {
			return nil
		}
		if p.Approver != "" {
			if p.Approver == actor && p.GrantVersion.Equal(nomination.UpdateTime) {
				return nil
			}
			return ErrConflict
		}
		return tx.Update(ref, []firestore.Update{{Path: "approver", Value: actor}, {Path: "grantVersion", Value: nomination.UpdateTime}})
	})
}

// Signer returns the current nominated room operator. Delegated consent is bound
// to the nomination revision, the request and the unchanged target resource.
func Signer(tx *firestore.Transaction, root *firestore.DocumentRef, group, id, actor, kind, target string, resourceUpdated time.Time) (string, error) {
	grant := grantRef(root, group)
	nomination, err := tx.Get(grant)
	if status.Code(err) == codes.NotFound {
		return "", ErrDenied
	}
	if err != nil {
		return "", err
	}
	signer, _ := nomination.Data()["userId"].(string)
	if !lineid.ValidUser(signer) {
		return "", ErrDenied
	}
	if signer == actor {
		return actor, nil
	}
	snap, err := tx.Get(grant.Collection("bindingRequests").Doc(id))
	if status.Code(err) == codes.NotFound {
		return "", ErrDenied
	}
	if err != nil {
		return "", err
	}
	var p proposal
	if err := snap.DataTo(&p); err != nil {
		return "", err
	}
	if p.Approver != signer || p.Kind != kind || p.Target != target || !p.GrantVersion.Equal(nomination.UpdateTime) {
		return "", ErrDenied
	}
	if time.Since(p.Created) >= 24*time.Hour || resourceUpdated.After(p.Created) {
		return "", ErrConflict
	}
	return signer, nil
}

// CheckMember asks the application to verify the named person outside Firestore.
type CheckMember string

func (CheckMember) Error() string           { return "verify current LINE group membership" }
func (m CheckMember) GroupMemberID() string { return string(m) }
