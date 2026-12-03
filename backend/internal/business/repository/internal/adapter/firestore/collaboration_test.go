package firestore

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"

	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

func TestRepositoryCollaborationLifecycle(t *testing.T) {
	host, _, err := net.SplitHostPort(os.Getenv("FIRESTORE_EMULATOR_HOST"))
	if err != nil || host != "127.0.0.1" && host != "localhost" {
		t.Skip("requires an isolated loopback Firestore emulator")
	}
	ctx := context.Background()
	client, err := firestore.NewClient(ctx, "repository-collaboration-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	store := &Store{Client: client, ChannelID: client.Collection("channels").NewDoc().ID}

	store.ActiveAccount = func(*firestore.Transaction, string) (bool, error) { return true, nil }
	owner := "11111111-1111-4111-8111-111111111111"
	guest := "22222222-2222-4222-8222-222222222222"
	first, other := strings.Repeat("a", 32), strings.Repeat("b", 32)
	for _, id := range []string{first, other} {
		if err := store.CreateRepository(ctx, owner, id, id, repository.OwnerUser, owner, "fixture-"+id); err != nil {
			t.Fatal(err)
		}
	}
	assertPermission := func(id, expectedOwner string, permission auth.RepositoryPermission, want bool) {
		t.Helper()
		var allowed bool
		err := client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			var err error
			allowed, err = store.AllowsRepository(tx, id, expectedOwner, guest, permission)
			return err
		})
		if err != nil || allowed != want {
			t.Fatalf("repository %s, permission %d = %v, %v; want %v", id, permission, allowed, err, want)
		}
	}
	assertVisible := func(want bool) {
		t.Helper()
		_, err := store.GetVisible(ctx, guest, first)
		if want && err != nil || !want && !errors.Is(err, repository.ErrNotFound) {
			t.Fatalf("GetVisible want %v, err %v", want, err)
		}
		page, err := store.ListVisible(ctx, guest, "", owner)
		if err != nil {
			t.Fatal(err)
		}
		if want && (len(page.Items) != 1 || page.Items[0].ID != first) || !want && len(page.Items) != 0 {
			t.Fatalf("ListVisible want %v, got %+v", want, page)
		}
	}
	assertPermission(first, owner, auth.ViewRepository, false)
	assertVisible(false)
	if err := store.ChangeCollaboration(ctx, first, guest, repository.CollaborationChange{Action: repository.GrantCollaboration, Target: guest, Role: auth.RoleWrite, RequestID: guest}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("unprivileged grant returned %v", err)
	}
	if err := store.ChangeCollaboration(ctx, first, owner, repository.CollaborationChange{Action: repository.GrantCollaboration, Target: guest, Role: auth.RoleAdmin, RequestID: guest}); !errors.Is(err, repository.ErrInput) {
		t.Fatalf("personal admin grant returned %v", err)
	}
	if err := SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, first, guest, auth.RoleWrite); err != nil {
		t.Fatal(err)
	}
	assertPermission(first, owner, auth.TriageIssues, true)
	assertVisible(true)
	assertPermission(first, owner, auth.ManageMilestones, true)
	assertPermission(first, owner, auth.ManageRepositoryAccess, false)
	assertPermission(other, owner, auth.ViewRepository, false)
	assertPermission(first, guest, auth.ViewRepository, false)
	if err := SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, first, guest, ""); err != nil {
		t.Fatal(err)
	}
	assertPermission(first, owner, auth.ViewRepository, false)
	assertVisible(false)

	orgID := "33333333-3333-4333-8333-333333333333"
	orgRepo := strings.Repeat("c", 32)
	store.FormalOwners = func(_ *firestore.Transaction, _ *firestore.DocumentRef, id string) ([]string, error) {
		if id == orgID {
			return []string{owner}, nil
		}
		return nil, nil
	}
	if err := store.CreateRepository(ctx, owner, orgRepo, orgRepo, repository.OwnerOrganization, orgID, "fixture-"+orgRepo); err != nil {
		t.Fatal(err)
	}
	assertPermission(orgRepo, orgID, auth.ViewRepository, false)
	for _, grant := range []struct {
		role               auth.RepositoryRole
		assign, milestones bool
	}{
		{auth.RoleRead, false, false},
		{auth.RoleTriage, true, false},
		{auth.RoleModerate, true, true},
	} {
		if err := SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, orgRepo, guest, grant.role); err != nil {
			t.Fatal(err)
		}
		assertPermission(orgRepo, orgID, auth.ViewRepository, true)
		assertPermission(orgRepo, orgID, auth.TriageIssues, grant.assign)
		assertPermission(orgRepo, orgID, auth.ManageMilestones, grant.milestones)
		assertPermission(orgRepo, orgID, auth.WriteRepositoryContent, false)
	}
	if _, err := store.repositoryRef(orgRepo).Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
		t.Fatal(err)
	}
	assertPermission(orgRepo, orgID, auth.ViewRepository, false)
}
