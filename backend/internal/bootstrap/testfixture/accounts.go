// Package testfixture wires emulator fixtures to the same account reader as bootstrap.
package testfixture

import (
	"testing"

	"cloud.google.com/go/firestore"
	identity "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
)

// ActiveAccounts creates the named test accounts and returns Identity's transactional reader.
func ActiveAccounts(t *testing.T, db *firestore.Client, accounts ...string) func(*firestore.Transaction, string) (bool, error) {
	t.Helper()
	for _, account := range accounts {
		if _, err := db.Collection("users").Doc(account).Set(t.Context(), map[string]string{"state": "active"}); err != nil {
			t.Fatal(err)
		}
	}
	return identity.ActiveAccountLookup(db)
}
