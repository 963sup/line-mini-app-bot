package composition

import (
	"context"
	"testing"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/adapter/firestore"
)

// SeedTestCollaboration supplies accepted grants to cross-module emulator tests.
func SeedTestCollaboration(t testing.TB, ctx context.Context, db *firestore.Client, channel, id, target string, role auth.RepositoryRole) error {
	t.Helper()
	return repodb.SeedTestCollaboration(t, ctx, db, channel, id, target, role)
}
