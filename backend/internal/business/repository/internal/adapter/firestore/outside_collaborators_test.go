package firestore

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

func TestOutsideCollaborators(t *testing.T) {
	if !strings.HasPrefix(os.Getenv("FIRESTORE_EMULATOR_HOST"), "127.0.0.1:") {
		t.Skip("requires loopback Firestore emulator")
	}
	ctx := context.Background()
	db, err := firestore.NewClient(ctx, "demo-outside-collaborators")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	const owner = "11111111-1111-4111-8111-111111111111"
	const guest = "22222222-2222-4222-8222-222222222222"
	const org = "33333333-3333-4333-8333-333333333333"
	id := strings.Repeat("b", 32)
	member, active := false, true
	store := &Store{Client: db, ChannelID: db.Collection("channels").NewDoc().ID,
		FormalOwners: func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error) {
			return []string{owner}, nil
		},
		ActiveAccount: func(_ *firestore.Transaction, actor string) (bool, error) {
			return actor == owner || actor == guest && active, nil
		},
		OrganizationVisible: func(_ *firestore.Transaction, _ *firestore.DocumentRef, id, actor string) (bool, error) {
			return id == org && actor == guest && member, nil
		},
	}
	if err := store.CreateRepository(ctx, owner, id, "example", repository.OwnerOrganization, org, "example"); err != nil {
		t.Fatal(err)
	}
	_, err = store.collaborationRef(id, guest).Set(ctx, collaborationDocument{ActorID: guest, Role: auth.RoleWrite, Version: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		page, err := store.ListOutsideCollaborators(ctx, org, id, owner, "")
		if err != nil || len(page.Items) != want || want == 1 && page.Items[0].UserID != guest {
			t.Fatalf("outside grants = %+v, err %v", page, err)
		}
	}
	check(1)
	member = true
	check(0)
	member = false
	active = false
	check(0)
	active = true
	check(1)
	for _, scope := range []struct{ org, actor string }{{org, guest}, {owner, owner}} {
		if _, err := store.ListOutsideCollaborators(ctx, scope.org, id, scope.actor, ""); !errors.Is(err, repository.ErrNotFound) {
			t.Fatalf("outside scope returned %v", err)
		}
	}
}
