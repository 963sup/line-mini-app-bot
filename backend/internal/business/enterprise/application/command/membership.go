package command

import (
	"context"
	"strings"
)

type MemberChange struct {
	EnterpriseID, Actor, Target, Role, RequestID string
	ExpectedVersion                              int64
}

func (c MemberChange) Valid() bool {
	return c.ExpectedVersion >= 0 && len(c.RequestID) > 0 && len(c.RequestID) <= 128 && strings.TrimSpace(c.RequestID) == c.RequestID &&
		(c.Role == "owner" || c.Role == "manager" || c.Role == "member" || c.Role == "removed")
}

type MembershipStore interface {
	SetMemberRole(context.Context, MemberChange) error
}
