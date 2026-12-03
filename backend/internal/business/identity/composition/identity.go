// Package composition assembles Identity for bootstrap and integration tests.
package composition

import (
	"cloud.google.com/go/firestore"
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	accountsdb "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/adapter/firestore"
	identityhttp "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/adapter/http"
	identityline "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/adapter/line"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/application/session"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"net/http"
)

type Authenticator struct{ handler identityhttp.Authenticator }

func NewAuthenticator(channel, liff string, verifier authentication.Verifier) *Authenticator {
	return &Authenticator{handler: identityhttp.Authenticator{ChannelID: channel, LIFFID: liff, Verifier: verifier}}
}

func (a *Authenticator) ChannelID() string { return a.handler.ChannelID }
func (a *Authenticator) LIFFID() string    { return a.handler.LIFFID }

func (a *Authenticator) BindAccounts(resolve func(context.Context, string) (string, error), sessions *Sessions) {
	a.handler.ResolveAccount = resolve
	if sessions == nil {
		a.handler.Sessions = nil
	} else {
		a.handler.Sessions = sessions.service
	}
}

func (a *Authenticator) BindProfiles(client *firestore.Client) {
	if client != nil {
		a.handler.Profiles = accountsdb.Accounts{Client: client}
	}
}

func (a *Authenticator) Register(mux *http.ServeMux) { a.handler.Register(mux) }

func (a *Authenticator) Authenticate(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	return a.handler.Authenticate(w, r)
}

func (a *Authenticator) AuthenticateOptional(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	return a.handler.AuthenticateOptional(w, r)
}

type Sessions struct{ service *session.Service }
type Accounts struct{ accounts identityline.Accounts }

func (a *Accounts) Resolve(ctx context.Context, subject string) (string, error) {
	return a.accounts.Resolve(ctx, subject)
}

type GroupMembership struct{ lookup identityline.GroupMembership }

func (m *GroupMembership) IsMember(ctx context.Context, group, actor string) (bool, error) {
	if m == nil {
		return (*identityline.GroupMembership)(nil).IsMember(ctx, group, actor)
	}
	return m.lookup.IsMember(ctx, group, actor)
}

func NewLINEAccounts(client *firestore.Client, provider string) *Accounts {
	return &Accounts{accounts: identityline.Accounts{Store: accountsdb.Accounts{Client: client}, Provider: provider}}
}

func ActiveAccountLookup(client *firestore.Client) func(*firestore.Transaction, string) (bool, error) {
	return (accountsdb.Accounts{Client: client}).ActiveInTransaction
}

func NewSessions(client *firestore.Client, issuer, provider, channel string) *Sessions {
	return &Sessions{service: session.New(&accountsdb.SessionStore{Client: client, Issuer: issuer, Provider: provider}, channel)}
}

func NewLINEGroupMembership(accounts *Accounts, remote interface {
	IsMember(context.Context, string, string) (bool, error)
}) *GroupMembership {
	lookup := &GroupMembership{lookup: identityline.GroupMembership{Remote: remote}}
	if accounts != nil {
		lookup.lookup.Accounts = &accounts.accounts
	}
	return lookup
}

// BylineLookup resolves current profile consent and account state in the content read transaction.
func BylineLookup(client *firestore.Client) func(*firestore.Transaction, string, string) (*identity.Attribution, error) {
	return (accountsdb.Accounts{Client: client}).Byline
}

func VisibleProfileAccountLookup(client *firestore.Client) func(*firestore.Transaction, string, string) (string, error) {
	return (accountsdb.Accounts{Client: client}).VisibleProfileAccount
}
