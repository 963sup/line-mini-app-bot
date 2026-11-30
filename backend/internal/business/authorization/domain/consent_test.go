package domain

import (
	"errors"
	"testing"
	"time"
)

func TestConsentDecisionAtExpiryAndNominationChange(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	b := Binding{Actor: "operator", Kind: "team", Target: "team-id"}
	consent := Consent{Kind: b.Kind, Target: b.Target, Created: created, Approver: b.Actor, GrantVersion: created}
	for _, tc := range []struct {
		name, action string
		version, now time.Time
		want         error
	}{
		{"same approval replay", "approve", created, created.Add(24*time.Hour - time.Nanosecond), nil},
		{"expires at deadline", "approve", created, created.Add(24 * time.Hour), ErrConflict},
		{"same operator newly nominated", "approve", created.Add(time.Second), created.Add(time.Minute), ErrConflict},
		{"unknown action", "other", created, created, ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write, err := consent.RecordApproval(b, tc.action, b.Actor, tc.version, tc.now)
			if write || !errors.Is(err, tc.want) {
				t.Fatalf("write=%t error=%v, want no write and %v", write, err, tc.want)
			}
		})
	}
}
