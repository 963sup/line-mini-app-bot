package firestore

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

// SeedTestCollaboration seeds an already accepted grant to exercise downstream resource policies.
func SeedTestCollaboration(t testing.TB, ctx context.Context, db *firestore.Client, channel, id, target string, role auth.RepositoryRole) error {
	t.Helper()
	if !testing.Testing() {
		return errors.New("repository fixture requires a Go test binary")
	}
	host, _, err := net.SplitHostPort(os.Getenv("FIRESTORE_EMULATOR_HOST"))
	if err != nil || host != "localhost" && !net.ParseIP(host).IsLoopback() {
		return errors.New("repository fixture requires a loopback emulator")
	}
	root := db.Collection("channels").Doc(channel)
	key := firestorekey.Digest([]byte(target))
	ref := root.Collection("repositories").Doc(id).Collection("collaborations").Doc(key)
	index := root.Collection("repositoryUsers").Doc(key).Collection("repositories").Doc(id)
	return db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if role == "" {
			return tx.Delete(ref)
		}
		if err := tx.Set(index, map[string]any{"repositoryId": id}); err != nil {
			return err
		}
		return tx.Set(ref, map[string]any{"actorId": target, "role": role, "version": firestorekey.Encode(id, target, string(role))})
	})
}
