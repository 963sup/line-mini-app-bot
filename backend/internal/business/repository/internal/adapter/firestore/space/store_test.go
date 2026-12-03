package firestore

import (
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/adapter/firestore"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	spaceentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/space"
)

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
)

func TestEmulatorSpaceReceiptsScopeAndPagination(t *testing.T) {
	host := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if host == "" {
		t.Skip("requires explicit loopback emulator")
	}
	h, _, e := net.SplitHostPort(host)
	if e != nil || (h != "localhost" && !net.ParseIP(h).IsLoopback()) {
		t.Fatal("only loopback emulator allowed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var random [8]byte
	if _, e = rand.Read(random[:]); e != nil {
		t.Fatal(e)
	}
	c, e := firestore.NewClient(ctx, "repository-space-test-"+hex.EncodeToString(random[:]))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	s := &Store{Client: c, ChannelID: "isolated-space-test"}
	r := repositoryentity.Repository{ID: strings.Repeat("a", 32), OwnerType: repositoryentity.OwnerUser, OwnerID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", Status: "ACTIVE"}
	repos := &repodb.Store{Client: c, ChannelID: s.ChannelID}
	s.AllowsRepository = repos.AllowsRepository
	if _, e = s.repositoryRef(r.ID).Set(ctx, map[string]any{"id": r.ID, "slug": "fixture-" + r.ID, "ownerId": r.OwnerID, "visibility": "private", "ownerType": r.OwnerType, "version": 1, "status": "ACTIVE"}); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	results := make([]spaceentity.Space, 3)
	errs := make([]error, 3)
	for i := range 3 {
		wg.Go(func() { results[i], errs[i] = s.Create(ctx, r, r.OwnerID, "same-space-key-12345", "一樓") })
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil {
			t.Fatal(e)
		}
		if results[i].ID != results[0].ID {
			t.Fatal("duplicate spaces")
		}
	}
	if _, e = s.Create(ctx, r, r.OwnerID, "same-space-key-12345", "different"); !errors.Is(e, spaceentity.ErrCreationConflict) {
		t.Fatalf("conflict=%v", e)
	}
	if _, e = s.Get(ctx, r, r.OwnerID, results[0].ID); e != nil {
		t.Fatal(e)
	}
	other := r
	other.ID = strings.Repeat("c", 32)
	if _, e = s.Get(ctx, other, r.OwnerID, results[0].ID); !errors.Is(e, spaceentity.ErrNotFound) {
		t.Fatalf("cross-repo=%v", e)
	}
	const reader = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	if err := repodb.SeedTestCollaboration(t, ctx, c, s.ChannelID, r.ID, reader, "write"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, r, reader, results[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := repodb.SeedTestCollaboration(t, ctx, c, s.ChannelID, r.ID, reader, ""); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get(ctx, r, reader, results[0].ID); !errors.Is(err, spaceentity.ErrNotFound) || v.ID != "" {
		t.Fatalf("revoked detail: %+v %v", v, err)
	}
	if page, err := s.List(ctx, r, reader, ""); !errors.Is(err, spaceentity.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("revoked list: %+v %v", page, err)
	}
	fixtures := make([]spaceentity.Space, 0, 20)
	for i := 0; i < 20; i++ {
		var id [16]byte
		if _, e := rand.Read(id[:]); e != nil {
			t.Fatal(e)
		}
		v := results[0]
		v.ID = hex.EncodeToString(id[:])
		fixtures = append(fixtures, v)
	}
	if e = c.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		for _, v := range fixtures {
			if err := tx.Create(s.repositoryRef(r.ID).Collection("spaces").Doc(v.ID), encode(v)); err != nil {
				return err
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	p, e := s.List(ctx, r, r.OwnerID, "")
	if e != nil || len(p.Items) != 20 || p.NextCursor == "" {
		t.Fatalf("page1=%+v err=%v", p, e)
	}
	second, e := s.List(ctx, r, r.OwnerID, p.NextCursor)
	if e != nil || len(second.Items) != 1 || second.NextCursor != "" {
		t.Fatalf("page2=%+v err=%v", second, e)
	}
	seen := map[string]bool{}
	for _, v := range append(p.Items, second.Items...) {
		if seen[v.ID] {
			t.Fatal("duplicate page item")
		}
		seen[v.ID] = true
	}
	if _, e = s.List(ctx, r, "other", p.NextCursor); !errors.Is(e, spaceentity.ErrInput) {
		t.Fatalf("actor cursor=%v", e)
	}
	if _, e = s.List(ctx, other, "actor", p.NextCursor); !errors.Is(e, spaceentity.ErrInput) {
		t.Fatalf("repo cursor=%v", e)
	}
	if err := repodb.SeedTestCollaboration(t, ctx, c, s.ChannelID, r.ID, reader, "write"); err != nil {
		t.Fatal(err)
	}
	key := "collaborator-space-key"
	created, err := s.Create(ctx, r, reader, key, "二樓")
	if err != nil {
		t.Fatal(err)
	}
	if err := repodb.SeedTestCollaboration(t, ctx, c, s.ChannelID, r.ID, reader, ""); err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"spaces", "spaceCreationReceipts"} {
		before, err := s.repositoryRef(r.ID).Collection(col).Documents(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		for _, deniedKey := range []string{key, "fresh-denied-space-key"} {
			if got, err := s.Create(ctx, r, reader, deniedKey, "二樓"); !errors.Is(err, spaceentity.ErrNotFound) || got.ID != "" {
				t.Fatalf("revoked create: %+v %v", got, err)
			}
		}
		after, err := s.repositoryRef(r.ID).Collection(col).Documents(ctx).GetAll()
		if err != nil || len(before) != len(after) {
			t.Fatalf("denial changed %s", col)
		}
		for i, row := range before {
			if row.Ref.Path != after[i].Ref.Path || !row.UpdateTime.Equal(after[i].UpdateTime) {
				t.Fatalf("denial mutated %s", row.Ref.Path)
			}
		}
	}
	if got, err := s.Get(ctx, r, r.OwnerID, created.ID); err != nil || got != created {
		t.Fatalf("denial changed created space: %+v %v", got, err)
	}
	if _, e = s.repositoryRef(r.ID).Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Create(ctx, r, r.OwnerID, "same-space-key-12345", "一樓"); !errors.Is(e, spaceentity.ErrNotFound) {
		t.Fatalf("inactive replay=%v", e)
	}
}
