package firestore

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	entity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRepositoryDeletionRestoresOnlyOriginalOwnerAccess(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-repository-deletion")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	owner, guest := uuid.NewString(), uuid.NewString()
	store := Store{Client: db, ChannelID: uuid.NewString(), ActiveAccount: func(_ *firestore.Transaction, actor string) (bool, error) {
		return actor == owner || actor == guest, nil
	}}
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := store.CreateRepository(ctx, owner, id, "Road", "USER", owner, "road"); err != nil {
		t.Fatal(err)
	}
	ref := store.repositoryRef(id)
	if _, err := ref.Update(ctx, []firestore.Update{{Path: "visibility", Value: "public"}}); err != nil {
		t.Fatal(err)
	}
	person := store.collaborationRef(id, guest)
	team := ref.Collection("teamGrants").Doc(uuid.NewString())
	room := store.lineBindingRef("group")
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := tx.Set(person, collaborationDocument{ActorID: guest, Role: "write", Version: strings.Repeat("a", 64)}); err != nil {
			return err
		}
		if err := tx.Set(team, map[string]any{"role": "admin"}); err != nil {
			return err
		}
		return tx.Set(room, map[string]any{"repositoryId": id, "status": "ACTIVE"})
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteRepository(ctx, guest, id, owner+"/road", 1); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("non-owner delete %v", err)
	}
	if err := store.DeleteRepository(ctx, owner, id, owner+"/road", 1); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteRepository(ctx, owner, id, owner+"/road", 1); err != nil {
		t.Fatal(err)
	}
	for _, viewer := range []string{"", guest, owner} {
		if _, err := store.GetOverview(ctx, viewer, id); !errors.Is(err, entity.ErrNotFound) {
			t.Fatalf("deleted overview actor %q: %v", viewer, err)
		}
	}
	for _, grant := range []*firestore.DocumentRef{person, team} {
		if _, err := grant.Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatalf("remaining grant %s: %v", grant.ID, err)
		}
	}
	binding, err := room.Get(ctx)
	if err != nil || binding.Data()["repositoryId"] != nil {
		t.Fatalf("room remained bound: %v %v", binding, err)
	}
	before, err := store.ListDeletedRepositories(ctx, owner, entity.OwnerUser, owner, "")
	if err != nil || len(before.Items) != 1 || before.Items[0].ID != id {
		t.Fatalf("deletion listing: %+v %v", before, err)
	}
	if _, err := store.RestoreRepository(ctx, guest, id, "road", 2); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("non-owner restore %v", err)
	}
	occupied := strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := store.CreateRepository(ctx, owner, occupied, "New Road", "USER", owner, "road"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RestoreRepository(ctx, owner, id, "road", 2); !errors.Is(err, entity.ErrSlugTaken) {
		t.Fatalf("occupied slug %v", err)
	}
	for range 2 {
		restored, err := store.RestoreRepository(ctx, owner, id, "original-road", 2)
		if err != nil || restored.Version != 3 || restored.ID != id || restored.Visibility != entity.Private {
			t.Fatalf("restore %+v %v", restored, err)
		}
	}
	if _, err := store.GetOverview(ctx, guest, id); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("revived private grant %v", err)
	}
	rows, err := ref.Collection("changes").Documents(context.Background()).GetAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("audit receipts %d %v", len(rows), err)
	}
	t.Run("concurrent alternative restore names commit one receipt", func(t *testing.T) {
		if err := store.DeleteRepository(ctx, owner, id, owner+"/original-road", 3); err != nil {
			t.Fatal(err)
		}
		type outcome struct {
			slug string
			err  error
		}
		outcomes := make(chan outcome, 2)
		for _, slug := range []string{"restored-a", "restored-b"} {
			go func() { _, err := store.RestoreRepository(ctx, owner, id, slug, 4); outcomes <- outcome{slug, err} }()
		}
		a, b := <-outcomes, <-outcomes
		if a.err != nil {
			a, b = b, a
		}
		if a.err != nil || !errors.Is(b.err, entity.ErrConflict) {
			t.Fatalf("restore results: %+v %+v", a, b)
		}
		old, err := store.repositorySlugRef(entity.OwnerUser, owner, "original-road").Get(ctx)
		if err != nil || old.Data()["repositoryId"] != id || old.Data()["alias"] != true {
			t.Fatalf("lost historical alias %v %v", old, err)
		}
		if _, err := store.repositorySlugRef(entity.OwnerUser, owner, b.slug).Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatalf("uncommitted name reservation: %v", err)
		}
		receipt, err := ref.Collection("changes").Doc("5").Get(ctx)
		if err != nil || receipt.Data()["slug"] != a.slug {
			t.Fatalf("commit and receipt mismatch: %v %v", receipt, err)
		}
	})

}
