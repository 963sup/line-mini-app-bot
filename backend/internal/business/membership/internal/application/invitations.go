// Package application implements membership governance and invitation use cases.
package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"slices"
	"strconv"
	"time"

	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"
)

var (
	ErrUnavailableInvitation = errors.New("invitation unavailable")
	ErrPendingInvitation     = errors.New("pending invitation already exists")
	ErrAlreadyMember         = errors.New("already an organization member")
)

const invitationLifetime = 7 * 24 * time.Hour

type Store interface {
	Run(context.Context, func(Work) error) error
}

type Work interface {
	Organization(id, userID string) (owners []string, ownerVersion int64, isMember bool, err error)
	RepositoryAuthority(repo, actor, target, role string) (string, error)
	RepositoryAcceptanceCurrent(id, target, key string) (bool, error)
	PendingInvitations(org string, owners []string, revision string, at time.Time) ([]PendingInvitation, error)
	ResolveInvitee(reader, handle string) (string, error)
	ActiveInvitee(user string) (bool, error)
	Invitation(key string) (membershipdomain.Invitation, bool, error)
	LatestInvitation(kind, id, target string) (string, error)
	CreateInvitation(key string, invitation membershipdomain.Invitation) error
	AcceptInvitation(key string, invitation membershipdomain.Invitation, at time.Time) error
	CloseInvitation(key, actor string, invitation membershipdomain.Invitation, state membershipdomain.InvitationState, at time.Time) error
	Roster(organizationID string) (Roster, error)
	Departure(organizationID, actorID, requestID string) (Departure, bool, error)
	SaveDeparture(organizationID, targetID string, departure Departure) error
	LastDeparture(organizationID, actorID string) (time.Time, error)
}

type Service struct {
	Store Store
	// Code derives an opaque code from trusted channel, actor and event facts.
	Code func(actorID, eventID string) string
}

func (s Service) Invite(ctx context.Context, actor, event, organization, handle string) (string, error) {
	return s.issue(ctx, actor, event, "organization", organization, handle, "member")
}

func (s Service) InviteRepository(ctx context.Context, actor, event, repo, handle, role string) (string, error) {
	return s.issue(ctx, actor, event, "repository", repo, handle, role)
}

func invitationAuthority(w Work, i membershipdomain.Invitation, actor string) (string, bool, error) {
	switch i.ResourceType {
	case "organization":
		owners, revision, member, err := w.Organization(i.ResourceID, i.TargetUserID)
		if err != nil {
			return "", false, err
		}
		if !slices.Contains(owners, actor) {
			return "", false, membership.ErrForbidden
		}
		return strconv.FormatInt(revision, 10), member, nil
	case "repository":
		revision, err := w.RepositoryAuthority(i.ResourceID, actor, i.TargetUserID, i.Role)
		if err == nil && revision == "" {
			return "", false, membership.ErrForbidden
		}
		return revision, false, err
	default:
		return "", false, ErrUnavailableInvitation
	}
}

func (s Service) issue(ctx context.Context, actor, event, kind, id, handle, role string) (string, error) {
	code := s.Code(actor, event)
	key := digest(code)
	issuedAt := time.Now()
	err := s.Store.Run(ctx, func(w Work) error {
		target, err := w.ResolveInvitee(actor, handle)
		if err != nil {
			return err
		}
		if target == "" || target == actor {
			return ErrUnavailableInvitation
		}
		invitation := membershipdomain.Invitation{
			ResourceType: kind, ResourceID: id, Role: role, IssuerID: actor, TargetUserID: target,
			State: membershipdomain.InvitationPending, IssuedAt: issuedAt, ExpiresAt: issuedAt.Add(invitationLifetime),
		}
		revision, member, err := invitationAuthority(w, invitation, actor)
		if err != nil {
			return err
		}
		if member {
			return ErrAlreadyMember
		}
		invitation.GovernanceRevision = revision
		prior, exists, err := w.Invitation(key)
		if err != nil {
			return err
		}
		now := time.Now()
		if exists {
			if prior.TargetUserID != target || prior.ResourceID != id || prior.ResourceType != kind || prior.Role != role || !prior.CanAccept(actor, revision, now) {
				return ErrUnavailableInvitation
			}
			return nil
		}
		latest, err := w.LatestInvitation(kind, id, target)
		if err != nil {
			return err
		}
		if latest != "" {
			existing, _, err := w.Invitation(latest)
			if err != nil {
				return err
			}
			if existing.CanAccept(existing.IssuerID, revision, now) {
				var departed time.Time
				if kind == "organization" {
					departed, err = w.LastDeparture(id, target)
					if err != nil {
						return err
					}
				}
				if existing.IssuedAt.After(departed) {
					return ErrPendingInvitation
				}
			}
		}
		return w.CreateInvitation(key, invitation)
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

func (s Service) Accept(ctx context.Context, actor, event, code string) error {
	// Use one service-side receipt time across transaction attempts.
	return s.acceptAt(ctx, actor, event, code, time.Now())
}

func (s Service) acceptAt(ctx context.Context, actor, event, code string, now time.Time) error {
	key := digest(code)
	return s.Store.Run(ctx, func(w Work) error {
		invitation, exists, err := w.Invitation(key)
		if err != nil {
			return err
		}
		if !exists || actor == "" || invitation.TargetUserID != actor {
			return ErrUnavailableInvitation
		}
		active, err := w.ActiveInvitee(actor)
		if err != nil {
			return err
		}
		if !active {
			return ErrUnavailableInvitation
		}
		if invitation.State == membershipdomain.InvitationAccepted && invitation.AcceptedEvent == event && invitation.ResourceType == "repository" {
			current, err := w.RepositoryAcceptanceCurrent(invitation.ResourceID, actor, key)
			if err != nil {
				return err
			}
			if !current {
				return ErrUnavailableInvitation
			}
			return nil
		}
		revision, member, err := invitationAuthority(w, invitation, invitation.IssuerID)
		if err != nil {
			return err
		}
		if invitation.State == membershipdomain.InvitationAccepted && invitation.AcceptedEvent == event && member {
			return nil
		}
		latest, err := w.LatestInvitation(invitation.ResourceType, invitation.ResourceID, actor)
		if err != nil {
			return err
		}
		if latest != key || !invitation.CanAccept(invitation.IssuerID, revision, now) {
			return ErrUnavailableInvitation
		}
		if member {
			return ErrAlreadyMember
		}
		if invitation.ResourceType == "organization" {
			departedAt, err := w.LastDeparture(invitation.ResourceID, actor)
			if err != nil {
				return err
			}
			if !departedAt.IsZero() && !invitation.IssuedAt.After(departedAt) {
				return ErrUnavailableInvitation
			}
		}
		invitation.State = membershipdomain.InvitationAccepted
		invitation.AcceptedEvent = event
		return w.AcceptInvitation(key, invitation, now)
	})
}

func (s Service) Revoke(ctx context.Context, actor, code string) error {
	return s.cancel(ctx, actor, "", digest(code))
}

func (s Service) CancelOrganization(ctx context.Context, actor, org, key string) error {
	if len(key) != 64 {
		return ErrUnavailableInvitation
	}
	if _, err := hex.DecodeString(key); err != nil {
		return ErrUnavailableInvitation
	}
	return s.cancel(ctx, actor, org, key)
}
func (s Service) cancel(ctx context.Context, actor, org, key string) error {
	return s.Store.Run(ctx, func(w Work) error {
		i, exists, err := w.Invitation(key)
		if err != nil {
			return err
		}
		if !exists {
			return ErrUnavailableInvitation
		}
		if org != "" && (org != i.ResourceID || i.ResourceType != "organization") {
			return ErrUnavailableInvitation
		}
		_, _, err = invitationAuthority(w, i, actor)
		if err != nil {
			return err
		}
		if i.State == membershipdomain.InvitationCancelled {
			return nil
		}
		if i.StateAt(time.Now()) != membershipdomain.InvitationPending {
			return ErrUnavailableInvitation
		}
		return w.CloseInvitation(key, actor, i, membershipdomain.InvitationCancelled, time.Now())
	})
}

func digest(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func (s Service) Decline(ctx context.Context, actor, code string) error {
	key := digest(code)
	return s.Store.Run(ctx, func(w Work) error {
		invitation, exists, err := w.Invitation(key)
		if err != nil {
			return err
		}
		if !exists || actor == "" || invitation.TargetUserID != actor {
			return ErrUnavailableInvitation
		}
		active, err := w.ActiveInvitee(actor)
		if err != nil {
			return err
		}
		if !active {
			return ErrUnavailableInvitation
		}
		if invitation.State == membershipdomain.InvitationDeclined {
			return nil
		}
		if invitation.StateAt(time.Now()) != membershipdomain.InvitationPending {
			return ErrUnavailableInvitation
		}
		return w.CloseInvitation(key, actor, invitation, membershipdomain.InvitationDeclined, time.Now())
	})
}

type PendingInvitation struct {
	ID        string
	Target    string
	ExpiresAt time.Time
}

func (s Service) ListInvitations(ctx context.Context, actor, org string) ([]PendingInvitation, error) {
	var items []PendingInvitation
	err := s.Store.Run(ctx, func(w Work) error {
		owners, revision, _, err := w.Organization(org, actor)
		if err != nil {
			return err
		}
		if !slices.Contains(owners, actor) {
			return membership.ErrForbidden
		}
		items, err = w.PendingInvitations(org, owners, strconv.FormatInt(revision, 10), time.Now())
		return err
	})
	return items, err
}
