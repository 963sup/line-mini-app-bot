// Package composition assembles Team and exposes its transaction operations.
package composition

import (
	"context"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	teamdb "github.com/963sup/line-mini-app-bot/internal/business/team/internal/adapter/firestore"
	teamhttp "github.com/963sup/line-mini-app-bot/internal/business/team/internal/adapter/http"
	grouphttp "github.com/963sup/line-mini-app-bot/internal/business/team/internal/adapter/http/group"
	teamline "github.com/963sup/line-mini-app-bot/internal/business/team/internal/adapter/line"
	teamevent "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/event"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
)

type Dependencies struct {
	OrganizationScope    func(*firestore.Transaction, *firestore.DocumentRef, string) (organization.Scope, error)
	EnterpriseScope      func(*firestore.Transaction, *firestore.DocumentRef, string) (enterprise.Scope, error)
	ConsumeBinding       func(*firestore.Transaction, *firestore.DocumentRef, authorization.Binding, time.Time, string) error
	DirectNomination     func(*firestore.Transaction, *firestore.DocumentRef, string, string) (func() error, error)
	EnterpriseRole       func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	OrganizationOwner    func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error)
	ActiveAccount        func(*firestore.Transaction, string) (bool, error)
	OrganizationMember   func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	TeamMember           func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string) (bool, error)
	OpenMembership       func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string, string) error
	RequireParentManager func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
}

type Team struct{ store teamdb.Store }

func New(db *firestore.Client, channel string, d Dependencies) *Team {
	return &Team{store: teamdb.Store{DB: db, Channel: channel,
		OrganizationScope: d.OrganizationScope, EnterpriseScope: d.EnterpriseScope, ConsumeBinding: d.ConsumeBinding,
		DirectNomination: d.DirectNomination, EnterpriseRole: d.EnterpriseRole, OrganizationOwner: d.OrganizationOwner,
		ActiveAccount:      d.ActiveAccount,
		OrganizationMember: d.OrganizationMember, TeamMember: d.TeamMember, OpenMembership: d.OpenMembership,
		RequireParentManager: d.RequireParentManager,
	}}
}

func Register(mux *http.ServeMux, auth governancehttp.Authenticator, responses governancehttp.ErrorResponses, entry *Team, verify func(context.Context, string, string) (bool, error)) {
	handler := teamhttp.Handler{Auth: auth, ErrorResponses: append(teamhttp.ErrorResponses(), responses...), VerifyGroupMember: verify}
	if entry != nil {
		handler.Store = entry.store
	}
	httpapi.RegisterTeams(mux, handler)
}

func (t *Team) EnterpriseTeams(tx *firestore.Transaction, root *firestore.DocumentRef, actor, id string, admin bool, organizations []enterprise.Link) ([]enterprise.Link, error) {
	return t.store.EnterpriseTeams(tx, root, actor, id, admin, organizations)
}

func MembershipParent(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (string, string, bool, error) {
	return teamdb.MembershipParent(tx, root, id)
}

type RoomCatalog struct{ catalog teamdb.GroupCatalog }

func (t *Team) Rooms(candidates func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, string, error)) *RoomCatalog {
	return &RoomCatalog{catalog: teamdb.GroupCatalog{Store: t.store, Candidates: candidates}}
}

func RegisterRooms(mux *http.ServeMux, auth governancehttp.Authenticator, rooms *RoomCatalog) {
	var catalog grouphttp.Catalog
	if rooms != nil {
		catalog = rooms.catalog
	}
	grouphttp.Register(mux, catalog, auth)
}

func (r *RoomCatalog) VisibleGroup(ctx context.Context, actor, id string) (bool, error) {
	return r.catalog.VisibleGroup(ctx, actor, id)
}
func (r *RoomCatalog) VisibleGroupIDs(ctx context.Context, actor, cursor string) ([]string, string, error) {
	return r.catalog.VisibleGroupIDs(ctx, actor, cursor)
}
func (r *RoomCatalog) AllowsGroup(tx *firestore.Transaction, root *firestore.DocumentRef, actor, id string) (bool, error) {
	return r.catalog.AllowsGroup(tx, root, actor, id)
}

type Observations struct{ store teamdb.LINEObservation }

func NewObservations(db *firestore.Client, channel string) *Observations {
	return &Observations{store: teamdb.LINEObservation{Store: teamdb.Store{DB: db, Channel: channel}}}
}

func (o *Observations) LINEObserver(lookup func(context.Context, string) string) linetransport.Observer {
	var observer *teamline.Observer
	if o != nil {
		observer = &teamline.Observer{Store: o.store, GroupName: lookup}
	}
	return linetransport.Observer{Observe: observer.Observe, Failure: "space temporarily unavailable"}
}

func (o *Observations) ObserveRoom(ctx context.Context, id, event, status, name string, at time.Time) error {
	return o.store.Observe(ctx, teamevent.Observation{GroupID: id, EventID: event, Status: status, Name: name, At: at})
}

func RepositoryTeams(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID string, candidates []string, member func(string) (bool, error)) ([]string, error) {
	return teamdb.RepositoryTeams(tx, root, organizationID, candidates, member)
}

func RepositoryTeamScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (string, []string, error) {
	return teamdb.RepositoryTeamScope(tx, root, id)
}

func RepositoryTeamCandidates(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID string) (map[string]string, error) {
	return teamdb.RepositoryTeamCandidates(tx, root, organizationID)
}

func RepositoryDelegationPath(tx *firestore.Transaction, root *firestore.DocumentRef, org, id string) (map[string]string, error) {
	return teamdb.RepositoryDelegationPath(tx, root, org, id)
}
