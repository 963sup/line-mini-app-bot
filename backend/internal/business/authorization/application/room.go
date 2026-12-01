package application

import (
	"context"

	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
)

type RoomApprovals struct {
	IsMember func(context.Context, string, string) (bool, error)
	Record   func(context.Context, authorizationdomain.Binding, string) error
}

func (a RoomApprovals) Submit(ctx context.Context, b authorizationdomain.Binding, action string) error {
	member, err := a.IsMember(ctx, b.Group, b.Actor)
	if err != nil {
		return err
	}
	if !member {
		return authorizationdomain.ErrDenied
	}
	return a.Record(ctx, b, action)
}

// CompleteBinding retries the resource transaction once with external evidence
// for the signer selected by the first attempt. The retry rechecks the grant.
func CompleteBinding(ctx context.Context, group string, verify func(context.Context, string, string) (bool, error), commit func(string) error, denied, unavailable error) error {
	err := commit("")
	signer, required := err.(*authorizationdomain.GroupMembershipCheckRequired)
	if !required {
		return err
	}
	if verify == nil {
		return unavailable
	}
	user := signer.SignerID
	member, err := verify(ctx, group, user)
	if err != nil {
		return err
	}
	if !member {
		return denied
	}
	return commit(user)
}
