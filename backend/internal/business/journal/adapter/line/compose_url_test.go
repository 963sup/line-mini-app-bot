package line

import "testing"

func TestComposeURLDoesNotGuessRepository(t *testing.T) {
	for _, ids := range [][]string{nil, {"invalid"}, {"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}} {
		if got := ComposeURL("https://liff.line.me/example", ids...); got != "https://liff.line.me/example?journal=1&journalCompose=1" {
			t.Fatalf("unexpected journal URL: %s", got)
		}
	}
}
