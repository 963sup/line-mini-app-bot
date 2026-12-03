package bootstrap

import (
	attendancecomposition "github.com/963sup/line-mini-app-bot/internal/business/attendance/composition"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"

	"context"
	"errors"
	"fmt"
	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"cloud.google.com/go/firestore"

	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/composition"

	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	explorecomposition "github.com/963sup/line-mini-app-bot/internal/business/explore/composition"

	journalcomposition "github.com/963sup/line-mini-app-bot/internal/business/journal/composition"
	labelcomposition "github.com/963sup/line-mini-app-bot/internal/business/label/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	milestonecomposition "github.com/963sup/line-mini-app-bot/internal/business/milestone/composition"

	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"

	searchcomposition "github.com/963sup/line-mini-app-bot/internal/business/search/composition"

	"github.com/963sup/line-mini-app-bot/internal/business/team"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	weather "github.com/963sup/line-mini-app-bot/internal/business/weather/composition"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
	"google.golang.org/api/pubsub/v1"
)

func Run() error {
	return runServer(serve)
}

func runServer(listen func(*http.ServeMux) error) (resultErr error) {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	shutdownTelemetry := httptransport.NewTelemetry(slog.Default())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		resultErr = errors.Join(resultErr, shutdownTelemetry(ctx))
	}()
	mux := http.NewServeMux()

	if err := browser.Register(mux); err != nil {
		return err
	}
	auth, endpointURL, err := newMiniAppAuthenticator(os.Getenv("LINE_MINI_APP_ENV"))
	if err != nil {
		return err
	}
	// Cloud Run revisions are immutable. Select the process role before creating
	// credentials, stores, worker callbacks or business HTTP handlers.
	switch role := os.Getenv("RUNTIME_EXECUTION_ROLE"); role {
	case "candidate":
		registerCandidate(mux, auth.LIFFID())
		return listen(mux)
	case "serving":
	default:
		return fmt.Errorf("unknown RUNTIME_EXECUTION_ROLE %q", role)
	}
	httptransport.RegisterGeolocationValidation(mux)
	// Open Firestore only when an enabled module needs it. Run owns the
	// client through startup and server shutdown.
	project, database := os.Getenv("GOOGLE_CLOUD_PROJECT"), os.Getenv("FIRESTORE_DATABASE_ID")
	firestoreConfigured := project != ""
	var db *firestore.Client
	getFirestore := func() (*firestore.Client, error) {
		if db != nil {
			return db, nil
		}
		client, err := firestoretx.NewClient(context.Background(), project, database)
		if err != nil {
			return nil, err
		}
		db = client
		return db, nil
	}
	defer func() {
		if db != nil {
			if closeErr := db.Close(); resultErr == nil {
				resultErr = closeErr
			}
		}
	}()
	profile := os.Getenv("LINE_MINI_APP_ENV")
	if profile == "" {
		profile = "developing"
	}
	miniProvider := os.Getenv("LINE_MINI_APP_" + strings.ToUpper(profile) + "_PROVIDER_ID")
	accounts, err := newLineAccounts(miniProvider, os.Getenv("LINE_MESSAGING_API_PROVIDER_ID"), firestoreConfigured, getFirestore)
	if err != nil {
		return err
	}
	sessions, err := newSessions(firestoreConfigured, getFirestore, auth.ChannelID(), miniProvider)
	if err != nil {
		return err
	}
	auth.BindAccounts(accounts.Resolve, sessions)
	auth.BindProfiles(db)
	auth.Register(mux)
	weather.RegisterHTTP(mux, auth, os.Getenv("CWA_API_KEY"))
	appURL := miniAppURL(auth.LIFFID())
	lineConfig := messagingEnvironment()
	if err := lineConfig.validate(); err != nil {
		return err
	}
	attendance, err := newAttendance(firestoreConfigured, getFirestore, lineConfig.channel)
	if err != nil {
		return err
	}
	var groupLookup func(context.Context, string) string
	lookup := func(ctx context.Context, group string) string {
		if groupLookup != nil {
			return groupLookup(ctx, group)
		}
		return ""
	}
	var attendanceMembership attendancecomposition.Membership
	if attendance != nil {
		attendanceMembership = lineMembership(accounts, lineConfig.token, 5*time.Second, httptransport.TraceTransport{})
	}
	punches := attendance.LINE(appURL, attendanceMembership, lookup)
	attendance.RegisterHTTP(mux, auth, attendanceMembership, lookup)
	objectcomposition.RegisterDocumentHTTP(mux, auth)
	var messaging *lineplatform.Messaging
	if token := lineConfig.token; token != "" {
		messaging, err = lineplatform.NewMessaging(token, &http.Client{Transport: httptransport.TraceTransport{}, Timeout: 10 * time.Second})
		if err != nil {
			return err
		}
	}
	summaries, recoverSummaries, err := configureSummary(context.Background(), mux, messaging, lineConfig.channel, firestoreConfigured, getFirestore)
	if err != nil {
		return err
	}
	membershipLookup := lineMembership(accounts, lineConfig.token, time.Second, httptransport.TraceTransport{})
	memberships := newMembershipStore(db, lineConfig.channel, identitycomposition.ActiveAccountLookup(db))
	var repositoryOwners *orgcomposition.Organization
	if sessions != nil && lineConfig.channel != "" {
		ownerContext := orgcomposition.New(db, lineConfig.channel, orgcomposition.Dependencies{EnterpriseScope: enterprisecomposition.ResourceScope, ParentIDs: membershipdb.ParentIDs, OrganizationMember: memberships.OrganizationMember, ActiveAccount: identitycomposition.ActiveAccountLookup(db)})
		repositoryOwners = ownerContext
	}
	var verifyRepositoryMember func(context.Context, string, string) (bool, error)
	if membershipLookup != nil {
		verifyRepositoryMember = membershipLookup.IsMember
	}
	repositoryStore, err := newRepositories(firestoreConfigured, getFirestore, lineConfig.channel, repositoryOwners, verifyRepositoryMember)
	if err != nil {
		return err
	}
	var lineTeams *teamcomposition.Observations
	var lineTeamClient *firestore.Client
	if firestoreConfigured && lineConfig.channel != "" && membershipLookup != nil {
		client, err := getFirestore()
		if err != nil {
			return err
		}
		lineTeamClient = client
		lineTeams = teamcomposition.NewObservations(client, lineConfig.channel)
	}
	var organizationEntry *orgcomposition.Organization
	var invitations *membershipdb.Invitations
	var membershipEntry *membershipdb.Membership
	governanceErrors := append(orgcomposition.ErrorResponses(), enterprisecomposition.ErrorResponses()...)
	var enterpriseEntry *enterprisecomposition.Enterprise
	var enterpriseLinks enterprisecomposition.ResourceLinks
	var teamEntry *teamcomposition.Team
	var verifyRoomMember func(context.Context, string, string) (bool, error)
	if lineTeams != nil {
		verifyRoomMember = membershipLookup.IsMember
	}
	if sessions != nil && lineConfig.channel != "" {
		channel := lineConfig.channel
		enterpriseEntry = enterprisecomposition.New(db, channel, enterprisecomposition.Membership{
			WriteRole: membershipdb.WriteEnterpriseRole, OtherOwner: membershipdb.HasOtherEnterpriseOwner,
			Role: memberships.EnterpriseRole, Open: membershipdb.OpenEnterprise, ParentIDs: membershipdb.ParentIDs,
		})
		organizationEntry = orgcomposition.New(db, channel, orgcomposition.Dependencies{OpenOrganization: membershipdb.OpenOrganization, FormalRoster: membershipdb.OrganizationRoster, ActiveAccount: identitycomposition.ActiveAccountLookup(db), ParentIDs: membershipdb.ParentIDs, EnterpriseNavigation: enterpriseEntry.NavigationFacts, EnterpriseScope: enterprisecomposition.ResourceScope, OrganizationMember: memberships.OrganizationMember, CanCreateEnterprise: enterprisecomposition.CanStartCreation, CreateEnterprise: enterpriseEntry.CreateFromConversation})
		teamEntry = teamcomposition.New(db, channel, teamcomposition.Dependencies{
			OrganizationScope: orgcomposition.ResourceScope, EnterpriseScope: enterprisecomposition.ResourceScope, DirectNomination: authorizationdb.DirectNomination, ConsumeBinding: authorizationdb.ConsumeBinding,
			EnterpriseRole: memberships.EnterpriseRole, OrganizationOwner: organizationEntry.FormalOwners,
			ActiveAccount:      identitycomposition.ActiveAccountLookup(db),
			OrganizationMember: memberships.OrganizationMember,
			TeamMember:         memberships.TeamMember,
			OpenMembership:     memberships.OpenTeamMembership, RequireParentManager: memberships.RequireTeamParentManager,
		})
		enterpriseLinks = enterprisecomposition.ResourceLinks{
			Affiliation: organizationEntry.EnterpriseAffiliation, Organizations: organizationEntry.EnterpriseOrganizations, Teams: teamEntry.EnterpriseTeams,
		}
		membershipEntry = memberships
		if repositoryStore != nil {
			memberships.BindRepositoryInvitations(repositoryStore.RepositoryInvitationAuthority, repositoryStore.AcceptRepositoryInvitation, repositoryStore.HasAcceptedRepositoryInvitation)
		}
		invitations = memberships.Invitations(lineConfig.secret)
	}
	orgcomposition.Register(mux, auth, governanceErrors, organizationEntry)
	registerAudit(mux, auth, db, lineConfig.channel, organizationEntry, membershipEntry)
	membershipdb.RegisterHTTP(mux, auth, membershipEntry, invitations, team.CanManageMember)
	enterprisecomposition.Register(mux, auth, governanceErrors, enterpriseEntry, enterpriseLinks)
	teamcomposition.Register(mux, auth, governanceErrors, teamEntry, verifyRoomMember)
	var roomCatalog *teamcomposition.RoomCatalog
	var groupCatalog journalGroupCatalog
	if lineTeams != nil {
		roomCatalog = teamcomposition.New(lineTeamClient, lineConfig.channel, teamcomposition.Dependencies{TeamMember: memberships.TeamMember}).Rooms(membershipdb.TeamCandidates)
		groupCatalog = roomCatalog
	}
	var projects *projectcomposition.Projects
	if sessions != nil {
		projects = newProjects(db, lineConfig.channel, repositoryStore, repositoryOwners)
	}
	journalcomposition.Register(mux, newJournals(groupCatalog, repositoryStore, projects), auth)
	teamcomposition.RegisterRooms(mux, auth, roomCatalog)
	authorizationdb.RegisterRoomApprovals(mux, auth, db, lineConfig.channel, verifyRoomMember)
	var repositories *repocomposition.Repositories
	if repositoryStore != nil {
		repositories = repositoryStore.Repositories
	}
	repocomposition.Register(mux, repositories, auth)
	explorecomposition.Register(mux, searchcomposition.Repositories(repositories), auth)
	labelStore, milestoneStore := newRepositoryContentStores(repositoryStore)
	registerWiki(mux, auth, repositoryStore)
	registerChanges(mux, auth, repositoryStore)
	labelcomposition.Register(mux, labelStore, auth)
	milestonecomposition.Register(mux, milestoneStore, auth)
	projectcomposition.Register(mux, projects, auth)
	issuecomposition.Register(mux, newIssues(labelStore, milestoneStore, repositoryStore), auth)
	objectcomposition.Register(mux, newObjects(repositoryStore), auth)
	discussioncomposition.Register(mux, newDiscussions(labelStore, repositoryStore), auth)
	groupLookup = registerLINE(mux, lineConfig, messaging, appURL, endpointURL, punches, summaries, repositories, lineTeams, organizationEntry, invitations, accounts.Resolve)
	var deliver func(context.Context) error
	if topic := os.Getenv("OBJECT_QUANTITY_PUBSUB_TOPIC"); topic != "" {
		if repositoryStore == nil || !regexp.MustCompile(`^projects/[a-zA-Z0-9-]+/topics/[A-Za-z][A-Za-z0-9._~%+-]{2,254}$`).MatchString(topic) {
			return errors.New("invalid Object event configuration: repository storage and full Pub/Sub topic required")
		}
		client, err := pubsub.NewService(context.Background())
		if err != nil {
			return err
		}
		deliver = objectcomposition.QuantityDelivery(repositoryStore.client, repositoryStore.channel, client, topic)
	}
	if recoverSummaries != nil || deliver != nil {
		if err := registerDelivery(mux, recoverSummaries, deliver); err != nil {
			return err
		}
	}
	return listen(mux)
}

func serve(mux *http.ServeMux) error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{
		BaseContext: func(net.Listener) context.Context { return ctx },
		Addr:        net.JoinHostPort("", port), Handler: httptransport.RequestDiagnostics(mux),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 100 * time.Second, IdleTimeout: 60 * time.Second,
	}
	result := make(chan error, 1)
	slog.Info("server starting", "port", port)
	go func() { result <- server.ListenAndServe() }()
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}
