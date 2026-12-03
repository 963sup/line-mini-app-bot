package domain

import "time"

type InvitationState string

const (
	InvitationPending   InvitationState = "pending"
	InvitationAccepted  InvitationState = "accepted"
	InvitationCancelled InvitationState = "cancelled"
	InvitationDeclined  InvitationState = "declined"
	InvitationExpired   InvitationState = "expired"
)

type Invitation struct {
	ResourceType       string
	ResourceID         string
	Role               string
	IssuerID           string
	TargetUserID       string
	GovernanceRevision string
	IssuedAt           time.Time
	ExpiresAt          time.Time
	AcceptedEvent      string
	State              InvitationState
}

// StateAt applies the exclusive deadline without relying on scheduled cleanup.
func (i Invitation) StateAt(now time.Time) InvitationState {
	if i.State == InvitationPending && !now.Before(i.ExpiresAt) {
		return InvitationExpired
	}
	return i.State
}

func (i Invitation) CanAccept(issuer, revision string, now time.Time) bool {
	return i.StateAt(now) == InvitationPending && issuer != "" && revision != "" &&
		i.IssuerID == issuer && i.GovernanceRevision == revision && !i.IssuedAt.IsZero() && !now.Before(i.IssuedAt)
}
