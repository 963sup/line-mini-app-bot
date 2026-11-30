package line

import (
	"context"
	"errors"

	identityapp "github.com/963sup/line-mini-app-bot/internal/business/identity/application"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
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
	id, err := a.Store.ResolveOrCreate(ctx, domain.ExternalIdentity{Issuer: lineplatform.Issuer, Provider: a.Provider, Subject: subject})
	if errors.Is(err, domain.ErrInvalidIdentity) || errors.Is(err, domain.ErrInactiveAccount) {
		return "", authentication.ErrAccountDenied
	}
	return string(id), err
}

type GroupMembership struct {
	Remote   *lineplatform.Membership
	Accounts *Accounts
}

func (m *GroupMembership) IsMember(ctx context.Context, group, actor string) (bool, error) {
	if m == nil || m.Accounts == nil || m.Remote == nil {
		return false, lineplatform.ErrMembershipUnavailable
	}
	subject, err := m.Accounts.Store.ExternalSubject(ctx, domain.UserID(actor), lineplatform.Issuer, m.Accounts.Provider)
	if err != nil {
		return false, err
	}
	return m.Remote.IsMember(ctx, group, subject)
}
