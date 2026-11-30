package application

import (
	"context"
	"errors"
	authorization "github.com/963sup/line-mini-app-bot/internal/business/authorization/application"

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
	return authorization.CompleteBinding(ctx, cmd.GroupID, check, func(signer string) error {
		return store.CommitLineBinding(ctx, cmd, signer)
	}, domain.ErrActivationDenied, errors.New("group membership verification unavailable"))
}
