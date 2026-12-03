package application

import (
	"context"
	"errors"
	"testing"
	"time"

	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"
)

type invitationRetryStore func(func(Work) error) error

func (s invitationRetryStore) Run(_ context.Context, fn func(Work) error) error { return s(fn) }

type invitationAttempt struct {
	Work
	issuedAt   time.Time
	departedAt time.Time
	expiresAt  time.Time
	savedAt    time.Time
}

func (*invitationAttempt) LatestInvitation(string, string, string) (string, error) {
	return digest("code"), nil
}

func (*invitationAttempt) ActiveInvitee(string) (bool, error) { return true, nil }

func (*invitationAttempt) Organization(string, string) ([]string, int64, bool, error) {
	return []string{"owner"}, 1, false, nil
}

func (w *invitationAttempt) Invitation(string) (membershipdomain.Invitation, bool, error) {
	return membershipdomain.Invitation{TargetUserID: "member", State: membershipdomain.InvitationPending, ResourceType: "organization", ResourceID: "org", IssuerID: "owner", GovernanceRevision: "1", IssuedAt: w.issuedAt, ExpiresAt: w.expiresAt}, true, nil
}

func (w *invitationAttempt) LastDeparture(string, string) (time.Time, error) {
	return w.departedAt, nil
}

func (w *invitationAttempt) AcceptInvitation(_ string, _ membershipdomain.Invitation, at time.Time) error {
	w.savedAt = at
	return nil
}

func TestAcceptUsesReceiptTimeAcrossTransactionAttempts(t *testing.T) {
	expiresAt := time.Now().Add(-time.Hour)
	receivedAt := expiresAt.Add(-time.Second)
	attempts := []*invitationAttempt{{issuedAt: receivedAt.Add(-time.Hour), expiresAt: expiresAt}, {issuedAt: receivedAt.Add(-time.Hour), expiresAt: expiresAt}}
	service := Service{Store: invitationRetryStore(func(fn func(Work) error) error {
		for _, attempt := range attempts {
			if err := fn(attempt); err != nil {
				return err
			}
		}
		return nil
	})}

	if err := service.acceptAt(t.Context(), "member", "event", "code", receivedAt); err != nil {
		t.Fatal(err)
	}
	for i, attempt := range attempts {
		if !attempt.savedAt.Equal(receivedAt) {
			t.Errorf("attempt %d used %v, want %v", i+1, attempt.savedAt, receivedAt)
		}
	}
	if err := service.acceptAt(t.Context(), "member", "event", "code", expiresAt); !errors.Is(err, ErrUnavailableInvitation) {
		t.Fatalf("accept at expiration: got %v, want %v", err, ErrUnavailableInvitation)
	}
}

func TestInvitationIssuedBeforeDepartureCannotReopenMembership(t *testing.T) {
	now := time.Now()
	attempt := &invitationAttempt{
		issuedAt:   now.Add(-time.Hour),
		departedAt: now.Add(-time.Minute),
		expiresAt:  now.Add(6 * 24 * time.Hour),
	}
	service := Service{Store: invitationRetryStore(func(fn func(Work) error) error { return fn(attempt) })}
	if err := service.acceptAt(t.Context(), "member", "event", "code", now); !errors.Is(err, ErrUnavailableInvitation) || !attempt.savedAt.IsZero() {
		t.Fatalf("stale invitation: err=%v saved=%v", err, attempt.savedAt)
	}
}
