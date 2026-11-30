package application

import (
	"context"
	"errors"

	"github.com/963sup/line-mini-app-bot/internal/business/team/domain"
)

type (
	ActivationStore interface {
		CommitActivation(context.Context, domain.Activation, bool) error
	}
	MembershipCheck func(context.Context, string, string) (bool, error)
)

func Activate(ctx context.Context, store ActivationStore, check MembershipCheck, cmd domain.Activation) error {
	err := store.CommitActivation(ctx, cmd, false)
	if !errors.Is(err, domain.ErrGroupMembershipRequired) {
		return err
	}
	if check == nil {
		return errors.New("group membership verification unavailable")
	}
	member, err := check(ctx, cmd.GroupID, cmd.Actor)
	if err != nil {
		return err
	}
	if !member {
		return domain.ErrActivationDenied
	}
	return store.CommitActivation(ctx, cmd, true)
}

type BindingStore interface {
	CommitLineBinding(context.Context, domain.LineBindingChange, string) error
}

func ChangeLineBinding(ctx context.Context, store BindingStore, check MembershipCheck, cmd domain.LineBindingChange) error {
	err := store.CommitLineBinding(ctx, cmd, "")
	member, required := err.(interface{ GroupMemberID() string })
	if !required {
		return err
	}
	if check == nil {
		return errors.New("group membership verification unavailable")
	}
	ok, err := check(ctx, cmd.GroupID, member.GroupMemberID())
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrActivationDenied
	}
	return store.CommitLineBinding(ctx, cmd, member.GroupMemberID())
}
