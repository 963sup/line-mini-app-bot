package organizationhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	attendancedb "github.com/963sup/line-mini-app-bot/internal/business/attendance/adapter/firestore"
	attendancehttp "github.com/963sup/line-mini-app-bot/internal/business/attendance/adapter/http"
	explorehttp "github.com/963sup/line-mini-app-bot/internal/business/explore/adapter/http"
	explorerepository "github.com/963sup/line-mini-app-bot/internal/business/explore/adapter/repository"
	explorequery "github.com/963sup/line-mini-app-bot/internal/business/explore/application/query"
	identityhttp "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/http"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repohttp "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/http"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	teamdb "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/firestore"
	groupevent "github.com/963sup/line-mini-app-bot/internal/business/team/domain/event"
	browser "github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
)

type chatMember string

func (group chatMember) IsMember(_ context.Context, id, _ string) (bool, error) {
	return id == string(group), nil
}

func runTeamBrowser(t *testing.T, out string, mux *http.ServeMux, teams teamdb.Store, observer teamdb.LINEObservation, user, org, repoGroup string, auth *identityhttp.Authenticator, repos *repodb.Store) {
	t.Helper()
	group := "C" + strings.Repeat("b", 32)
	if err := observer.Observe(t.Context(), groupevent.Observation{GroupID: group, EventID: "browser-join", Status: "ACTIVE", Name: "Browser room", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := teams.DB.Collection("channels").Doc(teams.Channel).Collection("lineGroupSetupOperators").Doc(group).Set(t.Context(), map[string]any{"userId": user}); err != nil {
		t.Fatal(err)
	}
	attendancehttp.RegisterAttendanceAPI(mux, attendancehttp.NewAttendance(&attendancedb.Attendance{Client: teams.DB, ChannelID: teams.Channel}, time.FixedZone("Taipei", 8*3600), chatMember(group), nil), auth)
	if _, err := teams.DB.Collection("channels").Doc(teams.Channel).Collection("lineGroupSetupOperators").Doc(repoGroup).Set(t.Context(), map[string]any{"userId": user}); err != nil {
		t.Fatal(err)
	}
	repohttp.Register(mux, &repoapp.Service{Store: repos, Governance: repos, VerifyGroupMember: chatMember(repoGroup).IsMember}, auth)
	explorehttp.Register(mux, explorequery.Service{
		Repositories: explorerepository.Source{Discovery: repoapp.Discovery{Store: repos}},
	}, auth)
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
