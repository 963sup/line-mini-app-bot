package firestore

import (
	"context"
	"errors"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	labeldomain "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
)

func TestRenameLabelPreservesIdentityAndCreationReplay(t *testing.T) {
	addr := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if addr == "" {
		t.Skip("requires loopback Firestore emulator")
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("requires loopback")
	}
	ctx := context.Background()
	c, err := firestore.NewClient(ctx, "labels-local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	s := Store{Client: c, ChannelID: c.Collection("channels").NewDoc().ID}
	repos := repodb.Store{Client: c, ChannelID: s.ChannelID}
	s.AllowsRepository = repos.AllowsRepository
	r := repositorydto.ContentScope{ID: strings.Repeat("1", 32), OwnerID: "22222222-2222-4222-8222-222222222222"}
	if _, err = s.repositoryRef(r.ID).Set(ctx, map[string]any{"id": r.ID, "ownerType": "USER", "ownerId": r.OwnerID, "status": "ACTIVE", "version": int64(1)}); err != nil {
		t.Fatal(err)
	}
	create := func(key, name string) labeldomain.Label {
		l, e := s.CreateLabel(ctx, r, r.OwnerID, key, name)
		if e != nil {
			t.Fatal(e)
		}
		return l
	}
	first := create("first-create", "old")
	create("second-create", "occupied")
	if _, err = s.RenameLabel(ctx, r, r.OwnerID, first.ID, "old", "Occupied"); !errors.Is(err, labeldomain.ErrNameConflict) {
		t.Fatal(err)
	}
	if _, err = s.RenameLabel(ctx, r, r.OwnerID, first.ID, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RenameLabel(ctx, r, r.OwnerID, first.ID, "old", "other"); !errors.Is(err, labeldomain.ErrStaleName) {
		t.Fatal(err)
	}
	create("third-create", "old")
	replay := create("first-create", "old")
	if replay.ID != first.ID || replay.Name != "new" {
		t.Fatal(replay)
	}
	const writer = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	if err := repos.SetCollaboration(ctx, r.ID, r.OwnerID, writer, "write"); err != nil {
		t.Fatal(err)
	}
	label, err := s.CreateLabel(ctx, r, writer, "delegated-key", "delegated")
	if err != nil {
		t.Fatal(err)
	}
	other := repositorydto.ContentScope{ID: strings.Repeat("2", 32), OwnerID: writer}
	if err := repos.CreateRepository(ctx, writer, other.ID, "other", "USER", writer); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameLabel(ctx, other, writer, label.ID, "delegated", "changed"); !errors.Is(err, labeldomain.ErrNotFound) {
		t.Fatalf("foreign label: %v", err)
	}
	foreign, err := s.ListLabels(ctx, other, writer, "")
	if err != nil || len(foreign.Items) != 0 {
		t.Fatalf("foreign list: %+v %v", foreign, err)
	}
	independent, err := s.CreateLabel(ctx, other, writer, "delegated-key", "delegated")
	if err != nil || independent.ID == label.ID || independent.RepositoryID != other.ID {
		t.Fatalf("cross-repository creation: %+v %v", independent, err)
	}
	snapshot := func() map[string]map[string]any {
		t.Helper()
		result := map[string]map[string]any{}
		for _, collection := range []string{"labels", "labelNames", "labelCreationReceipts"} {
			docs, err := s.repositoryRef(r.ID).Collection(collection).Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, doc := range docs {
				result[doc.Ref.Path] = doc.Data()
			}
		}
		return result
	}
	before := snapshot()
	if err := repos.SetCollaboration(ctx, r.ID, r.OwnerID, writer, ""); err != nil {
		t.Fatal(err)
	}
	if page, err := s.ListLabels(ctx, r, writer, ""); !errors.Is(err, labeldomain.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("revoked list: %+v %v", page, err)
	}
	for key, name := range map[string]string{"delegated-key": "delegated", "new-key": "new label"} {
		if _, err := s.CreateLabel(ctx, r, writer, key, name); !errors.Is(err, labeldomain.ErrNotFound) {
			t.Fatalf("revoked create: %v", err)
		}
	}
	if _, err := s.RenameLabel(ctx, r, writer, label.ID, "delegated", "changed"); !errors.Is(err, labeldomain.ErrNotFound) {
		t.Fatalf("revoked rename: %v", err)
	}
	if !reflect.DeepEqual(snapshot(), before) {
		t.Fatal("denied writes changed labels, names or receipts")
	}
	if err := repos.SetCollaboration(ctx, r.ID, r.OwnerID, writer, "write"); err != nil {
		t.Fatal(err)
	}
	replay, err = s.CreateLabel(ctx, r, writer, "delegated-key", "delegated")
	if err != nil || replay.ID != label.ID {
		t.Fatalf("restored replay: %+v %v", replay, err)
	}
	if _, err := s.RenameLabel(ctx, r, writer, label.ID, "delegated", "changed"); err != nil {
		t.Fatal(err)
	}

}
