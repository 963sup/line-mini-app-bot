// Package membershipdb maps invitation work to one Firestore transaction.
package membershipdb

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"io/fs"
	"slices"
	"sort"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/application"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var errMissingReader = errors.New("membership resource reader unavailable")

type Store struct {
	HasAcceptedRepositoryInvitation func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) (bool, error)
	RepositoryInvitationAuthority   func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string) (string, error)
	AcceptRepositoryInvitation      func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string, string) error
	ResolveProfile                  func(*firestore.Transaction, string, string) (string, error)
	ActiveAccount                   func(*firestore.Transaction, string) (bool, error)
	OrganizationScope               func(*firestore.Transaction, *firestore.DocumentRef, string) (name string, disabled bool, err error)
	EnterpriseScope                 func(*firestore.Transaction, *firestore.DocumentRef, string) (disabled bool, err error)
	TeamParent                      func(*firestore.Transaction, *firestore.DocumentRef, string) (string, string, bool, error)
	RemoveOwner                     func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
	EffectiveOwners                 func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, int64, error)
	DB                              *firestore.Client
	Channel                         string
}

func (s Store) Run(ctx context.Context, fn func(membershipapp.Work) error) error {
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
	Name         string
	Owners       []string
	OwnerVersion int64
}

func (w work) readOrganization(id string) (organizationRecord, error) {
	if uuid.Validate(id) != nil || len(id) != 36 {
		return organizationRecord{}, membership.ErrForbidden
	}
	if w.store.OrganizationScope == nil || w.store.EffectiveOwners == nil {
		return organizationRecord{}, errMissingReader
	}
	name, disabled, err := w.store.OrganizationScope(w.tx, w.root, id)
	if status.Code(err) == codes.NotFound || err == nil && disabled {
		return organizationRecord{}, membership.ErrForbidden
	}
	if err != nil {
		return organizationRecord{}, err
	}
	owners, version, err := w.store.EffectiveOwners(w.tx, w.root, id)
	if err != nil {
		return organizationRecord{}, err
	}
	return organizationRecord{Name: name, Owners: owners, OwnerVersion: version}, nil
}

func (w work) Organization(id, user string) ([]string, int64, bool, error) {
	record, err := w.readOrganization(id)
	if err != nil {
		return nil, 0, false, err
	}
	q, err := readQualification(w.tx, w.root, "organization", id, user)
	return record.Owners, record.OwnerVersion, q.ActiveFor("organization"), err
}

func (w work) invitation(key string) *firestore.DocumentRef {
	return w.root.Collection("membershipInvitations").Doc(key)
}

func (w work) Invitation(key string) (membershipdomain.Invitation, bool, error) {
	d, err := w.tx.Get(w.invitation(key))
	if status.Code(err) == codes.NotFound {
		return membershipdomain.Invitation{}, false, nil
	}
	if err != nil {
		return membershipdomain.Invitation{}, false, err
	}
	var invitation membershipdomain.Invitation
	err = d.DataTo(&invitation)
	return invitation, err == nil, err
}

func (w work) invitationTarget(kind, id, target string) *firestore.DocumentRef {
	return w.root.Collection("membershipInvitationTargets").Doc(firestorekey.Encode(kind, id, target))
}

func (w work) LatestInvitation(kind, id, target string) (string, error) {
	snap, err := w.tx.Get(w.invitationTarget(kind, id, target))
	if status.Code(err) == codes.NotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var index struct{ Key string }
	if err := snap.DataTo(&index); err != nil {
		return "", err
	}
	return index.Key, nil
}

func (w work) CreateInvitation(key string, invitation membershipdomain.Invitation) error {
	if err := w.tx.Set(w.invitationTarget(invitation.ResourceType, invitation.ResourceID, invitation.TargetUserID), map[string]string{"Key": key}); err != nil {
		return err
	}
	if err := w.tx.Create(w.invitation(key), invitation); err != nil {
		return err
	}
	return w.auditInvitation(key, invitation.IssuerID, "create_invitation", "", invitation, invitation.IssuedAt)
}

func (w work) AcceptInvitation(key string, invitation membershipdomain.Invitation, at time.Time) error {
	var err error
	switch invitation.ResourceType {
	case "organization":
		err = w.changeOrganizationMember(invitation.ResourceID, invitation.TargetUserID, true)
	case "repository":
		if w.store.AcceptRepositoryInvitation == nil {
			return errMissingReader
		}
		err = w.store.AcceptRepositoryInvitation(w.tx, w.root, invitation.ResourceID, invitation.IssuerID, invitation.TargetUserID, invitation.Role, key)
	default:
		return membershipapp.ErrUnavailableInvitation
	}
	if err != nil {
		return err
	}
	if err := w.tx.Set(w.invitation(key), invitation); err != nil {
		return err
	}
	return w.auditInvitation(key, invitation.TargetUserID, "accept_invitation", membershipdomain.InvitationPending, invitation, at)
}

func (w work) CloseInvitation(key, actor string, invitation membershipdomain.Invitation, state membershipdomain.InvitationState, at time.Time) error {
	action := "cancel_invitation"
	if state == membershipdomain.InvitationDeclined {
		action = "decline_invitation"
	}
	before := invitation.State
	invitation.State = state
	if err := w.tx.Set(w.invitation(key), invitation); err != nil {
		return err
	}
	return w.auditInvitation(key, actor, action, before, invitation, at)
}

func (w work) auditInvitation(key, actor, action string, before membershipdomain.InvitationState, invitation membershipdomain.Invitation, at time.Time) error {
	fact := map[string]any{
		"resourceType": invitation.ResourceType, "resourceId": invitation.ResourceID, "actorUserId": actor,
		"action": action, "at": at, "targetUserId": invitation.TargetUserID,
		"before": before, "after": invitation.State, "result": "success",
	}
	if invitation.ResourceType == "organization" {
		revision, err := strconv.ParseInt(invitation.GovernanceRevision, 10, 64)
		if err != nil {
			return err
		}
		fact["revision"] = revision
	} else {
		fact["governanceRevision"] = invitation.GovernanceRevision
	}
	return w.tx.Create(w.root.Collection("membershipAudits").Doc(action+"-"+key), fact)
}

func (w work) ResolveInvitee(reader, handle string) (string, error) {
	if w.store.ResolveProfile == nil {
		return "", errMissingReader
	}
	return w.store.ResolveProfile(w.tx, reader, handle)
}
func (w work) ActiveInvitee(user string) (bool, error) {
	if w.store.ActiveAccount == nil {
		return false, errMissingReader
	}
	return w.store.ActiveAccount(w.tx, user)
}

func (w work) RepositoryAcceptanceCurrent(id, target, key string) (bool, error) {
	if w.store.HasAcceptedRepositoryInvitation == nil {
		return false, errMissingReader
	}
	return w.store.HasAcceptedRepositoryInvitation(w.tx, w.root, id, target, key)
}
func (w work) RepositoryAuthority(repo, actor, target, role string) (string, error) {
	if w.store.RepositoryInvitationAuthority == nil {
		return "", errMissingReader
	}
	revision, err := w.store.RepositoryInvitationAuthority(w.tx, w.root, repo, actor, target, role)
	if errors.Is(err, fs.ErrPermission) {
		return "", membership.ErrForbidden
	}
	return revision, err
}
func (w work) PendingInvitations(org string, owners []string, revision string, at time.Time) ([]membershipapp.PendingInvitation, error) {
	docs, err := w.tx.Documents(w.root.Collection("membershipInvitations").Where("ResourceID", "==", org).Where("ResourceType", "==", "organization").Where("State", "==", membershipdomain.InvitationPending)).GetAll()
	if err != nil {
		return nil, err
	}
	items := make([]membershipapp.PendingInvitation, 0, len(docs))
	for _, doc := range docs {
		var i membershipdomain.Invitation
		if err := doc.DataTo(&i); err != nil {
			return nil, err
		}
		if !slices.Contains(owners, i.IssuerID) || !i.CanAccept(i.IssuerID, revision, at) {
			continue
		}
		latest, err := w.LatestInvitation(i.ResourceType, i.ResourceID, i.TargetUserID)
		if err != nil {
			return nil, err
		}
		if latest != doc.Ref.ID {
			continue
		}
		departed, err := w.LastDeparture(org, i.TargetUserID)
		if err != nil {
			return nil, err
		}
		if !i.IssuedAt.After(departed) {
			continue
		}
		active, err := w.ActiveInvitee(i.TargetUserID)
		if err != nil {
			return nil, err
		}
		if !active {
			continue
		}
		qualification, err := readQualification(w.tx, w.root, "organization", org, i.TargetUserID)
		if err != nil {
			return nil, err
		}
		if qualification.ActiveFor("organization") {
			continue
		}
		items = append(items, membershipapp.PendingInvitation{ID: doc.Ref.ID, Target: membership.MemberRef(org, i.TargetUserID), ExpiresAt: i.ExpiresAt})
	}
	sort.Slice(items, func(a, b int) bool {
		if items[a].ExpiresAt.Equal(items[b].ExpiresAt) {
			return items[a].ID < items[b].ID
		}
		return items[a].ExpiresAt.Before(items[b].ExpiresAt)
	})
	return items, nil
}
