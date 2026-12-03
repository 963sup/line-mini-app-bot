// Package composition assembles Membership for Bootstrap and integration tests.
package composition

import (
	"context"
	"net/http"

	"cloud.google.com/go/firestore"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/adapter/firestore"
	membershiphttp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/adapter/http"
	membershipline "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/adapter/line"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/internal/application"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
)

type ResourceReaders struct {
	ResolveProfile    func(*firestore.Transaction, string, string) (string, error)
	ActiveAccount     func(*firestore.Transaction, string) (bool, error)
	OrganizationScope func(*firestore.Transaction, *firestore.DocumentRef, string) (string, bool, error)
	RemoveOwner       func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
	EffectiveOwners   func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, int64, error)
	EnterpriseScope   func(*firestore.Transaction, *firestore.DocumentRef, string) (bool, error)
	TeamParent        func(*firestore.Transaction, *firestore.DocumentRef, string) (string, string, bool, error)
}

// OrganizationQualification reads current membership and organization lifecycle in the caller's transaction.
func OrganizationQualification(scope func(*firestore.Transaction, *firestore.DocumentRef, string) (string, bool, error)) func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error) {
	store := membershipdb.Store{OrganizationScope: scope}
	return store.OrganizationMember
}

type Membership struct{ store membershipdb.Store }

func New(db *firestore.Client, channel string, readers ResourceReaders) *Membership {
	return &Membership{store: membershipdb.Store{
		DB: db, Channel: channel,
		ResolveProfile: readers.ResolveProfile, ActiveAccount: readers.ActiveAccount, OrganizationScope: readers.OrganizationScope, EffectiveOwners: readers.EffectiveOwners, RemoveOwner: readers.RemoveOwner,
		EnterpriseScope: readers.EnterpriseScope, TeamParent: readers.TeamParent,
	}}
}

type Invitations struct{ service application.Service }

func (m *Membership) Invitations(secret string) *Invitations {
	if m.store.DB == nil || m.store.Channel == "" || secret == "" {
		return nil
	}
	return m.InvitationsWithCode(func(actor, event string) string {
		return membershipline.InvitationCode(m.store.Channel, secret, actor, event)
	})
}

func (m *Membership) InvitationsWithCode(code func(string, string) string) *Invitations {
	return &Invitations{service: application.Service{Store: m.store, Code: code}}
}

func (i *Invitations) Invite(ctx context.Context, actor, event, organization, handle string) (string, error) {
	return i.service.Invite(ctx, actor, event, organization, handle)
}

func (i *Invitations) InviteRepository(ctx context.Context, actor, event, repo, handle, role string) (string, error) {
	return i.service.InviteRepository(ctx, actor, event, repo, handle, role)
}

// BindRepositoryInvitations connects the grant owner before constructing Invitations.
func (m *Membership) BindRepositoryInvitations(authority func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string) (string, error), accept func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string, string) error, granted func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) (bool, error)) {
	m.store.RepositoryInvitationAuthority = authority
	m.store.AcceptRepositoryInvitation = accept
	m.store.HasAcceptedRepositoryInvitation = granted
}

func (i *Invitations) Accept(ctx context.Context, actor, event, code string) error {
	return i.service.Accept(ctx, actor, event, code)
}

func LINEHandler(invitations *Invitations) linetransport.Handler {
	if invitations == nil {
		return membershipline.Handler(nil)
	}
	return membershipline.Handler(&invitations.service)
}

func RegisterHTTP(mux *http.ServeMux, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, members *Membership, invitations *Invitations, canManage func(bool, bool, string, string) bool,
) {
	handler := membershiphttp.Handler{Auth: auth}
	if members != nil {
		handler.TeamRoster = members.store.TeamRoster
		handler.TeamMembers = &application.TeamMembers{Store: members.store, CanManage: canManage}
	}
	if invitations != nil {
		handler.Service = &invitations.service
	}
	httpapi.RegisterMembership(mux, handler)
}

type TeamMemberChange struct {
	TeamID, ActorID, TargetID, RequestID string
	Role                                 string
	ExpectedVersion                      int64
}

func (m *Membership) ChangeTeamMember(ctx context.Context, change TeamMemberChange, canManage func(bool, bool, string, string) bool) error {
	service := application.TeamMembers{Store: m.store, CanManage: canManage}
	return service.Change(ctx, application.TeamMemberChange(change))
}

func (m *Membership) OrganizationMember(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID, actor string) (bool, error) {
	return m.store.OrganizationMember(tx, root, organizationID, actor)
}

// OrganizationMemberGeneration returns the current active qualification, or zero.
func (m *Membership) OrganizationMemberGeneration(tx *firestore.Transaction, root *firestore.DocumentRef, org, actor string) (int64, error) {
	return m.store.OrganizationMemberGeneration(tx, root, org, actor)
}

func (m *Membership) TeamRole(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, parentKind, parentID, actor string) (string, error) {
	return m.store.TeamRole(tx, root, teamID, parentKind, parentID, actor)
}

func (m *Membership) TeamMember(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, parentKind, parentID, actor string) (bool, error) {
	return m.store.TeamMember(tx, root, teamID, parentKind, parentID, actor)
}

func (m *Membership) EnterpriseRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) (string, error) {
	return m.store.EnterpriseRole(tx, root, id, actor)
}

func (m *Membership) OpenTeamMembership(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, kind, parentID, actor, maintainer string) error {
	return m.store.OpenTeamMembership(tx, root, teamID, kind, parentID, actor, maintainer)
}

func (m *Membership) RequireTeamParentManager(tx *firestore.Transaction, root *firestore.DocumentRef, kind, parentID, actor string) error {
	return m.store.RequireTeamParentManager(tx, root, kind, parentID, actor)
}

func ParentIDs(tx *firestore.Transaction, root *firestore.DocumentRef, kind, actor string) ([]string, error) {
	return membershipdb.ParentIDs(tx, root, kind, actor)
}

func OrganizationRoster(tx *firestore.Transaction, root *firestore.DocumentRef, id string) ([]string, error) {
	return membershipdb.OrganizationRoster(tx, root, id)
}

func OpenOrganization(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) error {
	return membershipdb.OpenOrganization(tx, root, id, actor)
}

func OpenEnterprise(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) error {
	return membershipdb.OpenEnterprise(tx, root, id, actor)
}

func HasOtherEnterpriseOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id, except string) (bool, error) {
	return membershipdb.HasOtherEnterpriseOwner(tx, root, id, except)
}

func WriteEnterpriseRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor, role string) error {
	return membershipdb.WriteEnterpriseRole(tx, root, id, actor, role)
}

func TeamCandidates(tx *firestore.Transaction, root *firestore.DocumentRef, actor, after string) ([]string, string, error) {
	return membershipdb.TeamCandidates(tx, root, actor, after)
}

func (m *Membership) TeamGeneration(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, org, actor string) (int64, error) {
	return m.store.TeamGeneration(tx, root, teamID, org, actor)
}
