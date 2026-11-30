// Package membershipdb maps invitation work to one Firestore transaction.
package membershipdb

import (
	"context"
	"errors"
	entdto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/dto"
	orgdto "github.com/963sup/line-mini-app-bot/internal/business/organization/application/dto"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/domain"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var errMissingReader = errors.New("membership resource reader unavailable")

type Store struct {
	OrganizationScope func(*firestore.Transaction, *firestore.DocumentRef, string) (orgdto.Scope, error)
	EnterpriseScope   func(*firestore.Transaction, *firestore.DocumentRef, string) (entdto.Scope, error)
	TeamParent        func(*firestore.Transaction, *firestore.DocumentRef, string) (string, string, bool, error)
	OwnerRevision     func(*firestore.Transaction, *firestore.DocumentRef, string) (string, int64, error)
	DB                *firestore.Client
	Channel           string
}

func (s Store) Run(ctx context.Context, fn func(application.Work) error) error {
	root := s.DB.Collection("channels").Doc(s.Channel)
	return s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return fn(work{store: s, tx: tx, root: root})
	})
}

type work struct {
	store Store
	tx    *firestore.Transaction
	root  *firestore.DocumentRef
}

func (w work) organization(id string) *firestore.DocumentRef {
	return w.root.Collection("organizations").Doc(id)
}

type organizationRecord struct {
	Name, Owner  string
	OwnerVersion int64
}

func (w work) readOrganization(id string) (organizationRecord, error) {
	if uuid.Validate(id) != nil || len(id) != 36 {
		return organizationRecord{}, application.ErrForbidden
	}
	if w.store.OrganizationScope == nil || w.store.OwnerRevision == nil {
		return organizationRecord{}, errMissingReader
	}
	org, err := w.store.OrganizationScope(w.tx, w.root, id)
	if status.Code(err) == codes.NotFound || err == nil && org.Disabled {
		return organizationRecord{}, application.ErrForbidden
	}
	if err != nil {
		return organizationRecord{}, err
	}
	owner, version, err := w.store.OwnerRevision(w.tx, w.root, id)
	if status.Code(err) == codes.NotFound || err == nil && owner == "" {
		return organizationRecord{}, application.ErrForbidden
	}
	if err != nil {
		return organizationRecord{}, err
	}
	q, err := readQualification(w.tx, w.root, "organization", id, owner)
	if err != nil {
		return organizationRecord{}, err
	}
	if !q.ActiveFor("organization") {
		return organizationRecord{}, application.ErrForbidden
	}
	return organizationRecord{Name: org.Name, Owner: owner, OwnerVersion: version}, nil
}

func (w work) Organization(id, user string) (string, int64, bool, error) {
	record, err := w.readOrganization(id)
	if err != nil {
		return "", 0, false, err
	}
	q, err := readQualification(w.tx, w.root, "organization", id, user)
	return record.Owner, record.OwnerVersion, q.ActiveFor("organization"), err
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
