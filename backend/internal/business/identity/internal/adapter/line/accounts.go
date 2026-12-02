package line

import (
	"context"
	"errors"

	identityapp "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/application"
	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
)

type Accounts struct {
	Store    identityapp.Accounts
	Provider string
}

func (a *Accounts) Resolve(ctx context.Context, subject string) (string, error) {
	if !lineid.ValidUser(subject) {
		return "", authentication.ErrAccountDenied
	}
	id, err := a.Store.ResolveOrCreate(ctx, identitydomain.ExternalIdentity{Issuer: lineplatform.Issuer, Provider: a.Provider, Subject: subject})
	if errors.Is(err, identitydomain.ErrInvalidIdentity) || errors.Is(err, identitydomain.ErrInactiveAccount) {
		return "", authentication.ErrAccountDenied
	}
	return string(id), err
}

type GroupMembership struct {
	Remote interface {
		IsMember(context.Context, string, string) (bool, error)
	}
	Accounts *Accounts
}

func (m *GroupMembership) IsMember(ctx context.Context, group, actor string) (bool, error) {
	if m == nil || m.Accounts == nil || m.Remote == nil {
		return false, lineplatform.ErrMembershipUnavailable
	}
	subject, err := m.Accounts.Store.ExternalSubject(ctx, identitydomain.UserID(actor), lineplatform.Issuer, m.Accounts.Provider)
	if err != nil {
		return false, err
	}
	return m.Remote.IsMember(ctx, group, subject)
}
