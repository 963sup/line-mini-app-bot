// Package membershipdb maps invitation work to one Firestore transaction.
package membershipdb

import (
	"context"
	"slices"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/domain"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
	DB      *firestore.Client
	Channel string
}

func (s Store) Run(ctx context.Context, fn func(application.Work) error) error {
	root := s.DB.Collection("channels").Doc(s.Channel)
	return s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return fn(work{tx, root})
	})
}

type work struct {
	tx   *firestore.Transaction
	root *firestore.DocumentRef
}

func (w work) organization(id string) *firestore.DocumentRef {
	return w.root.Collection("organizations").Doc(id)
}

type organizationRecord struct {
	Name         string   `firestore:"name"`
	Owner        string   `firestore:"ownerUserId"`
	Members      []string `firestore:"memberUserIds"`
	Mode         string   `firestore:"membershipMode"`
	OwnerVersion int64    `firestore:"membershipOwnerVersion"`
	Disabled     bool     `firestore:"disabled"`
}

func (w work) readOrganization(id string) (organizationRecord, error) {
	var record organizationRecord
	if uuid.Validate(id) != nil || len(id) != 36 {
		return record, application.ErrForbidden
	}
	d, err := w.tx.Get(w.organization(id))
	if status.Code(err) == codes.NotFound {
		return record, application.ErrForbidden
	}
	if err != nil {
		return record, err
	}
	if err := d.DataTo(&record); err != nil {
		return organizationRecord{}, err
	}
	if record.Disabled || (record.Mode != "" && record.Mode != "legacy" && record.Mode != "membership") {
		return organizationRecord{}, application.ErrForbidden
	}
	if record.Mode == "membership" {
		state, err := w.tx.Get(w.root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", id)))
		if status.Code(err) == codes.NotFound {
			return organizationRecord{}, application.ErrForbidden
		}
		if err != nil {
			return organizationRecord{}, err
		}
		var authority struct {
			Owner   string `firestore:"ownerUserId"`
			Version int64  `firestore:"membershipOwnerVersion"`
		}
		if err := state.DataTo(&authority); err != nil {
			return organizationRecord{}, err
		}
		record.Owner, record.OwnerVersion = authority.Owner, authority.Version
		owner, err := readQualification(w.tx, w.root, "organization", id, record.Owner)
		if err != nil {
			return organizationRecord{}, err
		}
		if !owner.ActiveFor("organization") {
			return organizationRecord{}, application.ErrForbidden
		}
		record.Members = nil
	}
	if record.Owner == "" {
		return organizationRecord{}, application.ErrForbidden
	}
	return record, nil
}

func (w work) Organization(id, user string) (string, int64, bool, error) {
	record, err := w.readOrganization(id)
	if err == nil && record.Mode == "membership" {
		q, err := readQualification(w.tx, w.root, "organization", id, user)
		return record.Owner, record.OwnerVersion, q.ActiveFor("organization"), err
	}
	return record.Owner, record.OwnerVersion, record.Owner == user || slices.Contains(record.Members, user), err
}

func (w work) invitation(key string) *firestore.DocumentRef {
	return w.root.Collection("membershipInvitations").Doc(key)
}

func (w work) Invitation(key string) (domain.Invitation, bool, error) {
	d, err := w.tx.Get(w.invitation(key))
	if status.Code(err) == codes.NotFound {
		return domain.Invitation{}, false, nil
	}
	if err != nil {
		return domain.Invitation{}, false, err
	}
	var invitation domain.Invitation
	err = d.DataTo(&invitation)
	return invitation, err == nil, err
}

func (w work) CreateInvitation(key string, invitation domain.Invitation) error {
	return w.tx.Create(w.invitation(key), invitation)
}

func (w work) AcceptInvitation(key string, invitation domain.Invitation, at time.Time) error {
	if err := w.changeOrganizationMember(invitation.OrganizationID, invitation.AcceptedBy, true); err != nil {
		return err
	}
	if err := w.tx.Set(w.invitation(key), invitation); err != nil {
		return err
	}
	return w.tx.Create(w.root.Collection("membershipAudits").Doc(key), map[string]any{
		"resourceType": "organization", "resourceId": invitation.OrganizationID,
		"actorUserId": invitation.AcceptedBy, "action": "accept_invitation", "at": at,
	})
}

func (w work) RevokeInvitation(key string) error {
	return w.tx.Update(w.invitation(key), []firestore.Update{{Path: "Revoked", Value: true}})
}
