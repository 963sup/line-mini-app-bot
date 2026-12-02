// Package domain defines the consent required to bind a room to a resource.
package domain

import (
	"errors"
	"regexp"
	"time"
)

const consentLifetime = 24 * time.Hour

var (
	ErrInvalid  = errors.New("invalid group binding request")
	ErrDenied   = errors.New("group binding approval unavailable")
	ErrConflict = errors.New("group binding request expired or changed")
)

// Binding identifies one request for a specific target within a LINE group.
type Binding struct {
	Group, Request, Actor, Kind, Target string
}

var repositoryID = regexp.MustCompile("^[a-f0-9]{32}$")

func (b Binding) Valid(action string) bool {
	if !ValidUUID(b.Actor) || !ValidUUID(b.Request) || (action != "request" && action != "approve") {
		return false
	}
	switch b.Kind {
	case "team":
		return ValidUUID(b.Target)
	case "repository":
		return repositoryID.MatchString(b.Target)
	default:
		return false
	}
}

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
		return ErrConflict
	}
	return nil
}

// RecordApproval decides whether this attempt needs an approval write.
func (p Consent) RecordApproval(b Binding, action, operator string, revision, now time.Time) (bool, error) {
	switch action {
	case "request":
		if b.Actor != p.Requester {
			return false, ErrDenied
		}
	case "approve":
		if operator == "" || operator != b.Actor {
			return false, ErrDenied
		}
	default:
		return false, ErrInvalid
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
	return false, ErrConflict
}

func (p Consent) CheckDelegation(signer, kind, target string, nominationVersion, resourceUpdated, now time.Time) error {
	if signer == "" || nominationVersion.IsZero() || p.Approver != signer || p.Kind != kind || p.Target != target || !p.GrantVersion.Equal(nominationVersion) {
		return ErrDenied
	}
	if resourceUpdated.After(p.Created) {
		return ErrConflict
	}
	if !p.validAt(now) {
		return ErrConflict
	}
	return nil
}

// GroupMembershipCheckRequired signals that the signer must be verified outside the transaction.
type GroupMembershipCheckRequired struct {
	SignerID string
}

func (*GroupMembershipCheckRequired) Error() string { return "verify current LINE group membership" }
