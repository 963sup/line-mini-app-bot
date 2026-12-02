package cli

import (
	"bytes"
	"errors"
	"flag"
	"maps"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestOperatorCLILifecycle(t *testing.T) {
	host := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if host == "" {
		t.Skip("requires Firestore emulator")
	}
	address, _, err := net.SplitHostPort(host)
	if err != nil || !net.ParseIP(address).IsLoopback() {
		t.Fatal("requires loopback emulator")
	}
	channel, user := uuid.NewString(), uuid.NewString()
	group := "C" + strings.Repeat("a", 32)
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-local-operator")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").Doc(channel)
	grant := root.Collection("lineGroupSetupOperators").Doc(group)
	snapshot := func(t *testing.T) map[string]time.Time {
		t.Helper()
		docs, err := grant.Collection("operatorChanges").Documents(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		values := make(map[string]time.Time)
		for _, doc := range docs {
			values[doc.Ref.Path] = doc.UpdateTime
		}
		if doc, err := grant.Get(ctx); err == nil {
			values[grant.Path] = doc.UpdateTime
		} else if status.Code(err) != codes.NotFound {
			t.Fatal(err)
		}
		return values
	}
	run := func(channel, group string, args ...string) (string, error) {
		var out bytes.Buffer
		flags := flag.NewFlagSet("group-binding-admin", flag.ContinueOnError)
		err := RunGroupBindingAdmin(flags, append([]string{"-project", "demo-local-operator", "-channel", channel, "-group", group}, args...), &out)
		return strings.TrimSpace(out.String()), err
	}
	inspect := func(channel, group string) string {
		t.Helper()
		s, err := run(channel, group)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := inspect(channel, group); got != "revision=none" {
		t.Fatal(got)
	}
	if len(snapshot(t)) != 0 {
		t.Fatal("inspect created an empty grant")
	}
	nomination := []string{"-action", "nominate", "-expected", "none", "-user", user, "-ticket", "verification", "-request", uuid.NewString()}
	if _, err := run(channel, group, "-action", "nominate", "-request", uuid.NewString()); err == nil || len(snapshot(t)) != 0 {
		t.Fatal("incomplete nomination was saved")
	}
	if _, err := run(channel, group, nomination...); err != nil {
		t.Fatal(err)
	}
	nominated := snapshot(t)
	if len(nominated) != 2 || nominated[grant.Path].IsZero() || nominated[grant.Collection("operatorChanges").Doc(nomination[9]).Path].IsZero() {
		t.Fatal("nomination must atomically write grant and exact audit record")
	}
	state := inspect(channel, group)
	revision, owner, ok := strings.Cut(strings.TrimPrefix(state, "revision="), " user=")
	if !ok || owner != user || revision == "" {
		t.Fatal(state)
	}
	if got := inspect(channel, "C"+strings.Repeat("b", 32)); got != "revision=none" {
		t.Fatal(got)
	}
	if got := inspect(uuid.NewString(), group); got != "revision=none" {
		t.Fatal(got)
	}
	if strings.Contains(state, "verification") || !maps.Equal(nominated, snapshot(t)) {
		t.Fatal("inspection disclosed the ticket or changed grant data")
	}
	changed := append([]string(nil), nomination...)
	changed[5] = uuid.NewString()
	if _, err := run(channel, group, changed...); err == nil || !maps.Equal(nominated, snapshot(t)) {
		t.Fatal("changed nomination replay updated the grant")
	}
	revoke := []string{"-action", "revoke", "-expected", "none", "-ticket", "departure", "-request", uuid.NewString()}
	if _, err := run(channel, group, revoke...); err == nil || inspect(channel, group) != state || !maps.Equal(nominated, snapshot(t)) {
		t.Fatal("stale revocation changed grant")
	}
	revoke[3] = revision
	if _, err := run(channel, group, revoke...); err != nil {
		t.Fatal(err)
	}
	revoked := snapshot(t)
	if len(revoked) != 2 || !revoked[grant.Path].IsZero() || revoked[grant.Collection("operatorChanges").Doc(revoke[7]).Path].IsZero() {
		t.Fatal("revocation must atomically remove grant and record audit")
	}
	if _, err := run(channel, group, revoke...); err != nil {
		t.Fatal(err)
	}
	if _, err := run(channel, group, nomination...); err != nil {
		t.Fatal(err)
	}
	if got := inspect(channel, group); got != "revision=none" {
		t.Fatal("replay restored revoked grant", got)
	}
	if !maps.Equal(revoked, snapshot(t)) {
		t.Fatal("replayed operator change altered the grant or audit")
	}
	if _, err := run(channel, "bad-group"); err == nil || errors.Is(err, flag.ErrHelp) {
		t.Fatal("invalid group did not fail inspection validation")
	}
}
