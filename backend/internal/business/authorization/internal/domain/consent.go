// Package domain defines the consent required to bind a room to a resource.
package domain

import (
	"github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"time"
)

const consentLifetime = 24 * time.Hour

// Consent records the target and nomination revision approved for one request.
type Consent struct {
	Kind, Target, Requester, Approver string
	GrantVersion, Created             time.Time
}

func (p Consent) validAt(now time.Time) bool {
	return !p.Created.IsZero() && !now.Before(p.Created) && now.Sub(p.Created) < consentLifetime
}

func (p Consent) checkTarget(kind, target string, now time.Time) error {
	if p.Kind != kind || p.Target != target || !p.validAt(now) {
		return authorization.ErrConflict
	}
	return nil
}

// RecordApproval decides whether this attempt needs an approval write.
func (p Consent) RecordApproval(b authorization.Binding, action, operator string, revision, now time.Time) (bool, error) {
	switch action {
	case "request":
		if b.Actor != p.Requester {
			return false, authorization.ErrDenied
		}
	case "approve":
		if operator == "" || operator != b.Actor {
			return false, authorization.ErrDenied
		}
	default:
		return false, authorization.ErrInvalid
	}
	if err := p.checkTarget(b.Kind, b.Target, now); err != nil {
		return false, err
	}
	if action == "request" {
		return false, nil
	}
	if p.Approver == "" {
		return true, nil
	}
	if p.Approver == b.Actor && p.GrantVersion.Equal(revision) {
		return false, nil
	}
	return false, authorization.ErrConflict
}

func (p Consent) CheckDelegation(signer, kind, target string, nominationVersion, resourceUpdated, now time.Time) error {
	if signer == "" || nominationVersion.IsZero() || p.Approver != signer || p.Kind != kind || p.Target != target || !p.GrantVersion.Equal(nominationVersion) {
		return authorization.ErrDenied
	}
	if resourceUpdated.After(p.Created) {
		return authorization.ErrConflict
	}
	if !p.validAt(now) {
		return authorization.ErrConflict
	}
	return nil
}
