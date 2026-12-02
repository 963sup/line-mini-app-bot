package organizationhttp

import (
	"context"
	attendancecomposition "github.com/963sup/line-mini-app-bot/internal/business/attendance/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	explorecomposition "github.com/963sup/line-mini-app-bot/internal/business/explore/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/composition"

	searchcomposition "github.com/963sup/line-mini-app-bot/internal/business/search/composition"

	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	browser "github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
)

type chatMember string

func (group chatMember) IsMember(_ context.Context, id, _ string) (bool, error) {
	return id == string(group), nil
}

func runTeamBrowser(t *testing.T, out string, mux *http.ServeMux, db *firestore.Client, channel string, observer *teamcomposition.Observations, user, org, repoGroup string, auth *composition.Authenticator, repos *repocomposition.Repositories) {
	t.Helper()
	group := "C" + strings.Repeat("b", 32)
	if err := observer.ObserveRoom(t.Context(), group, "browser-join", "ACTIVE", "Browser room", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("channels").Doc(channel).Collection("lineGroupSetupOperators").Doc(group).Set(t.Context(), map[string]any{"userId": user}); err != nil {
		t.Fatal(err)
	}
	attendance, err := attendancecomposition.New(db, channel, time.FixedZone("Taipei", 8*3600))
	if err != nil {
		t.Fatal(err)
	}
	attendance.RegisterHTTP(mux, auth, chatMember(group), nil)
	if _, err := db.Collection("channels").Doc(channel).Collection("lineGroupSetupOperators").Doc(repoGroup).Set(t.Context(), map[string]any{"userId": user}); err != nil {
		t.Fatal(err)
	}
	repocomposition.Register(mux, repos, auth)
	explorecomposition.Register(mux, searchcomposition.Repositories(repos), auth)
	t.Setenv("FRONTEND_DIR", out)
	if err := browser.Register(mux); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/team_browser.py", server.URL, user, org, group, repoGroup)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}
