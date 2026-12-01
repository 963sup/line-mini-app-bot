package application

import (
	"context"
	"errors"

	authorizationapp "github.com/963sup/line-mini-app-bot/internal/business/authorization/application"

	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/domain"
)

type (
	ActivationStore interface {
		CommitActivation(context.Context, teamdomain.Activation, bool) error
	}
	MembershipCheck func(context.Context, string, string) (bool, error)
)

func Activate(ctx context.Context, store ActivationStore, check MembershipCheck, cmd teamdomain.Activation) error {
	err := store.CommitActivation(ctx, cmd, false)
	if !errors.Is(err, teamdomain.ErrGroupMembershipRequired) {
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
		return teamdomain.ErrActivationDenied
	}
	return store.CommitActivation(ctx, cmd, true)
}

type BindingStore interface {
	CommitLineBinding(context.Context, teamdomain.LineBindingChange, string) error
}

func ChangeLineBinding(ctx context.Context, store BindingStore, check MembershipCheck, cmd teamdomain.LineBindingChange) error {
	return authorizationapp.CompleteBinding(ctx, cmd.GroupID, check, func(signer string) error {
		return store.CommitLineBinding(ctx, cmd, signer)
	}, teamdomain.ErrActivationDenied, errors.New("group membership verification unavailable"))
}
