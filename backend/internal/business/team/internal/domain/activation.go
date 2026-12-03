package domain

import (
	"errors"
)

type (
	Activation      struct{ Actor, TeamID, GroupID, Scope, ManagementID, Maintainer, Name string }
	ActivationState struct {
		Active, Disconnected                   bool
		Scope, ManagementID, InitialMaintainer string
	}
)

var (
	ErrActivationDenied        = errors.New("team activation not permitted")
	ErrActivationConflict      = errors.New("team already has another management scope")
	ErrGroupMembershipRequired = errors.New("current group membership required for activation")
)

// Check returns replay=true when the requested opening has already been applied.
func (s ActivationState) Check(cmd Activation, verifiedGroupMember bool) (replay bool, err error) {
	if !s.Active || cmd.Actor == "" {
		return false, ErrActivationDenied
	}
	replay = s.Scope == cmd.Scope && s.ManagementID == cmd.ManagementID && s.InitialMaintainer == cmd.Maintainer
	unbound := s.Scope == "" && s.ManagementID == "" && s.InitialMaintainer == ""
	if !replay && !unbound {
		return false, ErrActivationConflict
	}
	if unbound && s.Disconnected {
		return false, ErrActivationDenied
	}
	if unbound && cmd.GroupID != "" && !verifiedGroupMember {
		return false, ErrGroupMembershipRequired
	}
	return replay, nil
}

type LineBindingChange struct {
	TeamID, GroupID, Actor, RequestID string
	Linked                            bool
}
