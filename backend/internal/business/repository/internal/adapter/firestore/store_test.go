package firestore

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	labelcomposition "github.com/963sup/line-mini-app-bot/internal/business/label/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"

	"cloud.google.com/go/firestore"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/composition"
	membershiptest "github.com/963sup/line-mini-app-bot/internal/business/internal/testfixture"
	labelcontract "github.com/963sup/line-mini-app-bot/internal/business/label"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

func TestUpdateAddressPersistsOnceAndRejectsStaleVersion(t *testing.T) {
	host := os.Getenv("FIRESTORE_EMULATOR_HOST")
	name, _, err := net.SplitHostPort(host)
	if err != nil || name != "127.0.0.1" && name != "localhost" {
		t.Skip("requires an isolated loopback Firestore emulator")
	}
	ctx := context.Background()
	client, err := firestore.NewClient(ctx, "repository-address-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	store := &Store{Client: client, ChannelID: "channel"}
	now := time.Now().UTC().Truncate(time.Microsecond)
	current := repositoryentity.Repository{
		ID: strings.Repeat("a", 32), OwnerType: repositoryentity.OwnerUser, OwnerID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
		Status: "ACTIVE", Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := store.repositoryRef(current.ID).Set(ctx, document{
		ID: current.ID, Slug: "fixture-" + current.ID, Visibility: repositoryentity.Private, OwnerType: string(current.OwnerType), OwnerID: current.OwnerID, Status: current.Status, Version: current.Version,
		CreatedAt: current.CreatedAt, UpdatedAt: current.UpdatedAt,
	}); err != nil {
		t.Fatal(err)
	}
	address, err := repositoryentity.NewAddress("TW", "100", "臺北市中正區")
	if err != nil {
		t.Fatal(err)
	}
	service := repoapp.Service{AddressWriter: store}
	if _, err := service.UpdateAddress(ctx, current.OwnerID, current.ID, 1, address, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	persisted, err := decode(store.repositoryRef(current.ID).Get(ctx))
	if err != nil || persisted.Version != 2 || persisted.Address == nil || *persisted.Address != address {
		t.Fatalf("persisted = %+v, err = %v", persisted, err)
	}
	if _, err := service.UpdateAddress(ctx, current.OwnerID, current.ID, 1, address, now.Add(time.Minute)); !errors.Is(err, repositoryentity.ErrConflict) {
		t.Fatalf("stale update error = %v", err)
	}
	persisted, err = decode(store.repositoryRef(current.ID).Get(ctx))
	if err != nil || persisted.Version != 2 || persisted.Address == nil || *persisted.Address != address {
		t.Fatalf("after rejected update = %+v, err = %v", persisted, err)
	}
}

func TestGroupObservationSeparatesOwnerAndBindingLifecycle(t *testing.T) {
	host := os.Getenv("FIRESTORE_EMULATOR_HOST")
	name, _, err := net.SplitHostPort(host)
	if err != nil || name != "127.0.0.1" && name != "localhost" {
		t.Skip("requires an isolated loopback Firestore emulator")
	}
	ctx := context.Background()
	client, err := firestore.NewClient(ctx, "repository-binding-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	store := &Store{Client: client, ChannelID: client.Collection("channels").NewDoc().ID}
	owner := "11111111-1111-4111-8111-111111111111"
	group := "C" + strings.Repeat("2", 32)
	at := time.Now().UTC()
	event := repositoryentity.GroupObservation{GroupID: group, Status: "INACTIVE", EventID: "leave-first", At: at}
	if err := store.ObserveGroup(ctx, event); err != nil {
		t.Fatal(err)
	}
	event.Status, event.EventID = "ACTIVE", "stale"
	if err := store.ObserveGroup(ctx, event); err != nil {
		t.Fatal(err)
	}
	room, err := store.lineBindingRef(group).Get(ctx)
	if err != nil || room.Data()["status"] != "INACTIVE" {
		t.Fatal(room, err)
	}
	event.At, event.EventID = at.Add(time.Millisecond), "join"
	event.Users = []string{owner}
	if err := store.ObserveGroup(ctx, event); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetByGroupID(ctx, group); !errors.Is(err, repositoryentity.ErrNotFound) {
		t.Fatal(err)
	}
	repos, err := store.channel().Collection("repositories").Documents(ctx).GetAll()
	if err != nil || len(repos) != 0 {
		t.Fatal("observation created a repository", repos, err)
	}
	rid := strings.Repeat("b", 32)
	if _, err = store.repositoryRef(rid).Set(ctx, document{ID: rid, Visibility: repositoryentity.Private, Slug: "fixture-" + rid, OwnerID: owner, OwnerType: "USER", Status: "ACTIVE", Version: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.lineBindingRef(group).Update(ctx, []firestore.Update{{Path: "repositoryId", Value: rid}}); err != nil {
		t.Fatal(err)
	}
	event.At, event.EventID = at.Add(2*time.Millisecond), "activity"
	if err := store.ObserveGroup(ctx, event); err != nil {
		t.Fatal(err)
	}
	repository, err := store.GetByGroupID(ctx, group)
	if err != nil || repository.OwnerType != repositoryentity.OwnerUser || repository.OwnerID != owner || repository.Status != "ACTIVE" || repository.InteractionGroupID != group {
		t.Fatalf("repository = %+v, err = %v", repository, err)
	}
	binding, err := store.lineBindingRef(group).Get(ctx)
	if err != nil || binding.Ref.ID == group {
		t.Fatalf("binding key must not expose external group identity: %v, %v", binding, err)
	}
	var bindingData lineBindingDocument
	if err := binding.DataTo(&bindingData); err != nil || bindingData.GroupID != group || bindingData.RepositoryID != repository.ID {
		t.Fatalf("binding = %+v, err = %v", bindingData, err)
	}
	repositoryData, err := store.repositoryRef(repository.ID).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := repositoryData.Data()["groupId"]; exists {
		t.Fatal("repository duplicates the group binding")
	}
	page, err := store.ListVisible(ctx, owner, "", "")
	if err != nil || len(page.Items) != 1 || page.Items[0].InteractionGroupID != group {
		t.Fatalf("candidate binding projection = %+v, %v", page, err)
	}
	if err := store.ObserveGroup(ctx, repositoryentity.GroupObservation{GroupID: group, Status: "INACTIVE", EventID: "leave", At: at.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetByGroupID(ctx, group); !errors.Is(err, repositoryentity.ErrNotFound) {
		t.Fatalf("inactive binding lookup = %v", err)
	}
	persisted, err := decode(store.repositoryRef(repository.ID).Get(ctx))
	if err != nil || persisted.Status != "ACTIVE" || persisted.OwnerID != owner {
		t.Fatalf("repository lifecycle followed binding: %+v, %v", persisted, err)
	}
}

func TestRepositoryWritesUseCurrentOrganizationQualification(t *testing.T) {
	host, _, err := net.SplitHostPort(os.Getenv("FIRESTORE_EMULATOR_HOST"))
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Skip("requires loopback Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "repository-qualification-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	root := client.Collection("channels").NewDoc()
	org := root.Collection("organizations").Doc("11111111-1111-4111-8111-111111111111")
	user := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	store := &Store{Client: client, ChannelID: root.ID}
	organizations := orgcomposition.New(client, root.ID, orgcomposition.Dependencies{OrganizationMember: (membershipdb.New(nil, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope})).OrganizationMember})
	store.FormalOwners = organizations.FormalOwners
	store.OrganizationVisible = organizations.VisibleTo
	service := repoapp.Service{Store: store, AddressWriter: store}
	const rid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	repo := root.Collection("repositories").Doc(rid)
	if _, err := repo.Set(ctx, document{ID: rid, Visibility: repositoryentity.Private, Slug: "fixture-" + rid, OwnerID: org.ID, OwnerType: "ORGANIZATION", Version: 1, Status: "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	if _, err := membershiptest.Organization(ctx, org, user); err != nil {
		t.Fatal(err)
	}
	qual := root.Collection("memberships").Doc(firestorekey.Encode("organization", org.ID, user))
	if _, err := qual.Set(ctx, map[string]any{"status": "active", "role": "member", "generation": 1, "version": 1}); err != nil {
		t.Fatal(err)
	}
	address, err := repositoryentity.NewAddress("TW", "", "臺北")
	if err != nil {
		t.Fatal(err)
	}
	member := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	if _, err := membershiptest.SetActive(ctx, org, member, true); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, member, rid); !errors.Is(err, repositoryentity.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := service.UpdateAddress(ctx, member, rid, 1, address, time.Now()); !errors.Is(err, repositoryentity.ErrNotFound) {
		t.Fatalf("ordinary member address write: %v", err)
	}
	other := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	if _, err := membershiptest.Organization(ctx, root.Collection("organizations").Doc("22222222-2222-4222-8222-222222222222"), other); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, other, rid); !errors.Is(err, repositoryentity.ErrNotFound) {
		t.Fatal("cross-organization read", err)
	}
	if _, err := service.UpdateAddress(ctx, other, rid, 1, address, time.Now()); !errors.Is(err, repositoryentity.ErrNotFound) {
		t.Fatal("cross-organization management", err)
	}
	current, err := service.UpdateAddress(ctx, user, rid, 1, address, time.Now())
	if err != nil || current.Version != 2 {
		t.Fatalf("qualified member: %+v %v", current, err)
	}
	if _, err := service.Get(ctx, user, rid); err != nil {
		t.Fatal(err)
	}
	scope := repository.ContentScope{ID: current.ID, OwnerID: current.OwnerID}
	labelStore := labelcomposition.New(client, root.ID, labelcomposition.Dependencies{
		ResolveScope:     func(context.Context, string, string) (repository.ContentScope, error) { return scope, nil },
		AllowsRepository: store.AllowsRepository,
	})
	label, err := labelStore.Create(ctx, user, current.ID, "create-label-receipt", "工程")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := labelStore.Rename(ctx, member, current.ID, label.ID, "工程", "協作"); !errors.Is(err, labelcontract.ErrNotFound) {
		t.Fatalf("membership alone authorized label write: %v", err)
	}
	if err := SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, rid, member, "write"); err != nil {
		t.Fatal(err)
	}
	if _, err := labelStore.Rename(ctx, member, current.ID, label.ID, "工程", "協作"); err != nil {
		t.Fatal(err)
	}
	// The revoking transaction observes the repository version at its serialization point.
	writing := make(chan error, 1)
	go func() {
		_, err := service.UpdateAddress(ctx, user, rid, current.Version, address, time.Now())
		writing <- err
	}()
	var observed int64
	err = client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		item, err := decode(tx.Get(repo))
		if err != nil {
			return err
		}
		observed = item.Version
		return tx.Delete(qual)
	})
	if err != nil {
		t.Fatal(err)
	}
	writeErr := <-writing
	if observed == current.Version {
		if !errors.Is(writeErr, repositoryentity.ErrNotFound) {
			t.Fatalf("revocation first: %v", writeErr)
		}
	} else if observed != current.Version+1 || writeErr != nil {
		t.Fatalf("address first: version %d, error %v", observed, writeErr)
	}
	before, err := repo.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateAddress(ctx, user, rid, current.Version, address, time.Now()); !errors.Is(err, repositoryentity.ErrNotFound) {
		t.Fatalf("revoked member: %v", err)
	}
	if _, err := labelStore.Create(ctx, user, current.ID, "create-label-receipt", "工程"); !errors.Is(err, labelcontract.ErrNotFound) {
		t.Fatalf("revoked replay: %v", err)
	}
	if _, err := labelStore.Rename(ctx, user, current.ID, label.ID, "協作", "已改"); !errors.Is(err, labelcontract.ErrNotFound) {
		t.Fatalf("revoked rename: %v", err)
	}
	snap, err := repo.Collection("labels").Doc(label.ID).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := snap.DataAt("name")
	if err != nil || persisted != "協作" {
		t.Fatalf("denied rename changed label: %+v, %v", persisted, err)
	}
	after, err := repo.Get(ctx)
	if err != nil || !after.UpdateTime.Equal(before.UpdateTime) {
		t.Fatalf("denied write changed repository: %v", err)
	}
}

func TestRepositorySetupWithoutTeam(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "repository-governance")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := client.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	store := &Store{Client: client, ChannelID: client.Collection("channels").NewDoc().ID}
	store.ConsumeBinding = authorizationdb.ConsumeBinding
	actor := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	id := strings.Repeat("c", 32)
	group := "C" + strings.Repeat("d", 32)
	const slug = "project-files"
	for range 2 {
		if err := store.CreateRepository(ctx, actor, id, "Project files", repositoryentity.OwnerUser, actor, slug); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CreateRepository(ctx, actor, id, "different", repositoryentity.OwnerUser, actor, slug); err != repositoryentity.ErrConflict {
		t.Fatal(err)
	}
	o := repositoryentity.GroupObservation{GroupID: group, Status: "ACTIVE", EventID: "join", At: time.Now()}
	if err := store.ObserveGroup(ctx, o); err != nil {
		t.Fatal(err)
	}
	linkID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	unlinkID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	app := repoapp.Service{Governance: store, VerifyGroupMember: func(context.Context, string, string) (bool, error) { return true, nil }}
	link := func() error { return app.ChangeLineBinding(ctx, actor, id, group, linkID, true) }
	if err := link(); err != repositoryentity.ErrNotFound {
		t.Fatal(err)
	}
	if _, err := store.channel().Collection("lineGroupSetupOperators").Doc(group).Set(ctx, map[string]any{"userId": actor}); err != nil {
		t.Fatal(err)
	}
	if err := link(); err != nil {
		t.Fatal(err)
	}
	if got, err := store.GetByGroupID(ctx, group); err != nil || got.ID != id {
		t.Fatal(got, err)
	}
	if got, err := store.GroupRepository(ctx, actor, group); err != nil || got != id {
		t.Fatalf("current owner cannot resolve: %q %v", got, err)
	}
	if got, err := store.ResolveRepository(ctx, actor, repositoryentity.OwnerUser, actor, slug); err != nil || got.ID != id || got.OwnerID != actor {
		t.Fatalf("linked repository changed owner namespace: %+v, %v", got, err)
	}
	stranger := "11111111-1111-4111-8111-111111111111"
	if _, err := store.GroupRepository(ctx, stranger, group); err != repositoryentity.ErrNotFound {
		t.Fatal("LINE member saw private repository", err)
	}
	if _, err := store.GetLineBinding(ctx, stranger, id); err != repositoryentity.ErrNotFound {
		t.Fatal("unauthorized binding query", err)
	}
	o.Status = "INACTIVE"
	o.EventID = "leave"
	o.At = o.At.Add(time.Second)
	if err := store.ObserveGroup(ctx, o); err != nil {
		t.Fatal(err)
	}
	if got, err := store.GetLineBinding(ctx, actor, id); err != nil || got == nil || *got != group {
		t.Fatal("manager lost offline link", got, err)
	}
	app.VerifyGroupMember = nil
	if err := app.ChangeLineBinding(ctx, actor, id, group, unlinkID, false); err != nil {
		t.Fatal(err)
	}
	if err := link(); err != nil {
		t.Fatal(err)
	}
	if got, err := store.ResolveRepository(ctx, actor, repositoryentity.OwnerUser, actor, slug); err != nil || got.ID != id || got.OwnerID != actor {
		t.Fatalf("unlinked repository changed owner namespace: %+v, %v", got, err)
	}
	snap, err := store.lineBindingRef(group).Get(ctx)
	if err != nil || snap.Data()["repositoryId"] != nil {
		t.Fatal(snap, err)
	}
	o.Status, o.EventID, o.At = "ACTIVE", "rejoin", o.At.Add(time.Second)
	if err := store.ObserveGroup(ctx, o); err != nil {
		t.Fatal(err)
	}
	if _, err := store.channel().Collection("lineGroupSetupOperators").Doc(group).Set(ctx, map[string]any{"userId": actor}); err != nil {
		t.Fatal(err)
	}
	operator := "22222222-2222-4222-8222-222222222222"
	nomination := store.channel().Collection("lineGroupSetupOperators").Doc(group)
	nominate := func(user string) {
		t.Helper()
		if _, err := nomination.Set(ctx, map[string]any{"userId": user}); err != nil {
			t.Fatal(err)
		}
	}
	nominate(operator)
	recordApproval := authorizationdb.NewBindingRecorder(store.Client, store.ChannelID)
	consent := func(key string) {
		t.Helper()
		for _, step := range []struct{ actor, action string }{{stranger, "request"}, {operator, "approve"}} {
			if err := recordApproval(ctx, authorizationdomain.Binding{Group: group, Request: key, Actor: step.actor, Kind: "repository", Target: id}, step.action); err != nil {
				t.Fatal(err)
			}
		}
	}
	key := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	consent(key)
	nominate(actor)
	nominate(operator)
	app.VerifyGroupMember = func(_ context.Context, g, user string) (bool, error) { return g == group && user == operator, nil }
	if err := app.ChangeLineBinding(ctx, actor, id, group, key, true); err != repositoryentity.ErrNotFound {
		t.Fatalf("replaced nomination restored old consent: %v", err)
	}
	key = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	consent(key)
	if err := app.ChangeLineBinding(ctx, actor, id, group, key, true); err != nil {
		t.Fatal(err)
	}
	if err := app.ChangeLineBinding(ctx, actor, id, group, "ffffffff-ffff-4fff-8fff-ffffffffffff", false); err != nil {
		t.Fatal(err)
	}
	nominate(actor)
	other := strings.Repeat("e", 32)
	if err := store.CreateRepository(ctx, actor, other, "Other", repositoryentity.OwnerUser, actor, "fixture-"+other); err != nil {
		t.Fatal(err)
	}
	app.VerifyGroupMember = func(context.Context, string, string) (bool, error) { return true, nil }
	results := make(chan error, 2)
	for _, rid := range []string{id, other} {
		go func() {
			results <- app.ChangeLineBinding(ctx, actor, rid, group, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", true)
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, repositoryentity.ErrConflict) {
		t.Fatal("competing links", first, second)
	}
}
