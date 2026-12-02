package application

import (
	"context"

	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization"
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
