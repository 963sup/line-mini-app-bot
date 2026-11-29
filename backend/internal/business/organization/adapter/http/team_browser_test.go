package organizationhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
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
	for _, path := range []string{"/miniapp", "/miniapp/missing-punch"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, filepath.Join(out, path+".html")) })
	}
	mux.Handle("/", http.FileServer(http.Dir(out)))
	server := httptest.NewServer(mux)
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/team_browser.py", server.URL, string(*user), org, group)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}
