package organizationhttp

import (
	"context"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repohttp "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/http"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	repoentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	browser "github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	attendancedb "github.com/963sup/line-mini-app-bot/internal/business/attendance/adapter/firestore"
	attendancehttp "github.com/963sup/line-mini-app-bot/internal/business/attendance/adapter/http"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	teamdb "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/firestore"
	grouphttp "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/http/group"
	groupevent "github.com/963sup/line-mini-app-bot/internal/business/team/domain/event"
)

type chatMember string

func (group chatMember) IsMember(_ context.Context, id, _ string) (bool, error) {
	return id == string(group), nil
}

func runTeamBrowser(t *testing.T, out string, mux *http.ServeMux, teams teamdb.Store, observer teamdb.LINEObservation, user *actor, org string) {
	t.Helper()
	group := "C" + strings.Repeat("b", 32)
	if err := observer.Observe(t.Context(), groupevent.Observation{GroupID: group, EventID: "browser-join", Status: "ACTIVE", Name: "Browser room", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := teams.DB.Collection("channels").Doc(teams.Channel).Collection("lineGroupSetupOperators").Doc(group).Set(t.Context(), map[string]any{"userId": string(*user)}); err != nil {
		t.Fatal(err)
	}
	grouphttp.Register(mux, teamdb.GroupCatalog{Store: teams, Candidates: membershipdb.TeamCandidates}, user)
	attendancehttp.RegisterAttendanceAPI(mux, attendancehttp.NewAttendance(&attendancedb.Attendance{Client: teams.DB, ChannelID: teams.Channel}, time.FixedZone("Taipei", 8*3600), chatMember(group), nil), user)
	repoGroup := "C" + strings.Repeat("d", 32)
	repos := &repodb.Store{Client: teams.DB, ChannelID: teams.Channel}
	if err := repos.ObserveGroup(t.Context(), repoentity.GroupObservation{GroupID: repoGroup, Status: "ACTIVE", At: time.Now(), EventID: "repo-join"}); err != nil {
		t.Fatal(err)
	}
	if _, err := teams.DB.Collection("channels").Doc(teams.Channel).Collection("lineGroupSetupOperators").Doc(repoGroup).Set(t.Context(), map[string]any{"userId": string(*user)}); err != nil {
		t.Fatal(err)
	}
	repohttp.Register(mux, &repoapp.Service{Store: repos, Governance: repos, VerifyGroupMember: chatMember(repoGroup).IsMember}, user)
	t.Setenv("FRONTEND_DIR", out)
	if err := browser.Register(mux); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mux)
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/team_browser.py", server.URL, string(*user), org, group, repoGroup)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}
