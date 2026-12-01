package line

import "testing"

func TestJournalURLDoesNotGuessRepository(t *testing.T) {
	for _, ids := range [][]string{nil, {"invalid"}, {"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}} {
		if got := JournalURL("https://liff.line.me/example", ids...); got != "https://liff.line.me/example?journal=1&journalCompose=1" {
			t.Fatalf("unexpected journal URL: %s", got)
		}
	}
}
