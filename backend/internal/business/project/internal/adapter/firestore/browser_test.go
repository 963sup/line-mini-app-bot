package firestore_test

import (
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"

	"cloud.google.com/go/firestore"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/http"
	projectsource "github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/repository"
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application"

	"github.com/google/uuid"
)

func TestProjectSettingsBrowserRoundTrip(t *testing.T) {
	out := os.Getenv("MINIAPP_BROWSER_EXPORT")
	if out == "" {
		t.Skip("set MINIAPP_BROWSER_EXPORT to the built miniapp out directory")
	}
	host, _, err := net.SplitHostPort(os.Getenv("FIRESTORE_EMULATOR_HOST"))
	if err != nil || host != "localhost" && !net.ParseIP(host).IsLoopback() {
		t.Fatal("requires a loopback Firestore emulator")
	}
	if _, err := os.Stat(filepath.Join(out, "miniapp", "projects.html")); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "project-browser-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Firestore client: %v", err)
		}
	})
	channel := uuid.NewString()
	actor := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	orgs := orgcomposition.New(client, channel, orgcomposition.Dependencies{OrganizationMember: (membershipdb.New(nil, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope})).OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs})
	org, err := orgs.Create(ctx, actor, "Audit team")
	if err != nil {
		t.Fatal(err)
	}
	collaborator := uuid.NewString()
	store := &projectdb.Store{Access: projectAccessFixture(t, client, actor, collaborator), Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel, OrganizationVisible: orgs.VisibleTo}
	repos := repocomposition.New(client, channel, repocomposition.Dependencies{})
	mux := http.NewServeMux()
	projecthttp.Register(mux, &projectapp.Service{ChangeAccess: store.ChangeAccess, AuthorizeOrganization: store.AuthorizeOrganization, Store: store, Sources: projectsource.Sources{Lookup: repos.LookupVisibleReference}}, auth{})
	repocomposition.Register(mux, repos, auth{})
	organizations := orgs
	orgcomposition.Register(mux, auth{}, orgcomposition.ErrorResponses(), organizations)
	mux.HandleFunc("GET /miniapp/projects", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(out, "miniapp", "projects.html"))
	})
	mux.Handle("/", http.FileServer(http.Dir(out)))
	server := httptest.NewServer(mux)
	defer server.Close()
	cmd := exec.CommandContext(ctx, "python3", "testdata/project_browser.py", server.URL, actor, org, collaborator)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}
