package cli

import (
	"bytes"
	"flag"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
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
	nomination := []string{"-action", "nominate", "-expected", "none", "-user", user, "-ticket", "verification", "-request", uuid.NewString()}
	if _, err := run(channel, group, nomination...); err != nil {
		t.Fatal(err)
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
	revoke := []string{"-action", "revoke", "-expected", "none", "-ticket", "departure", "-request", uuid.NewString()}
	if _, err := run(channel, group, revoke...); err == nil || inspect(channel, group) != state {
		t.Fatal("stale revocation changed grant")
	}
	revoke[3] = revision
	if _, err := run(channel, group, revoke...); err != nil {
		t.Fatal(err)
	}
	if _, err := run(channel, group, nomination...); err != nil {
		t.Fatal(err)
	}
	if got := inspect(channel, group); got != "revision=none" {
		t.Fatal("replay restored revoked grant", got)
	}
}
