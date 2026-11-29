package firestore

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/testutil/membershipfixture"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	db "cloud.google.com/go/firestore"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	repositoryapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	labels "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity/labels"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

func TestUpdateAddressPersistsOnceAndRejectsStaleVersion(t *testing.T) {
	host := os.Getenv("FIRESTORE_EMULATOR_HOST")
	name, _, err := net.SplitHostPort(host)
	if err != nil || name != "127.0.0.1" && name != "localhost" {
		t.Skip("requires an isolated loopback Firestore emulator")
	}
	ctx := context.Background()
	client, err := db.NewClient(ctx, "repository-address-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	store := &Store{Client: client, ChannelID: "channel"}
	now := time.Now().UTC().Truncate(time.Microsecond)
	current := repositoryDomainEntity.Repository{
		ID: strings.Repeat("a", 32), OwnerType: repositoryDomainEntity.OwnerUser, OwnerID: "U" + strings.Repeat("b", 32),
		Status: "ACTIVE", Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := store.repositoryRef(current.ID).Set(ctx, document{
		ID: current.ID, OwnerType: string(current.OwnerType), OwnerID: current.OwnerID, Status: current.Status, Version: current.Version,
		CreatedAt: current.CreatedAt, UpdatedAt: current.UpdatedAt,
	}); err != nil {
		t.Fatal(err)
	}
	address, err := repositoryDomainEntity.NewAddress("TW", "100", "臺北市中正區")
	if err != nil {
		t.Fatal(err)
	}
	service := repositoryapp.Service{AddressWriter: store}
	if _, err := service.UpdateAddress(ctx, current.OwnerID, current.ID, 1, address, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	persisted, err := store.GetByID(ctx, current.ID)
	if err != nil || persisted.Version != 2 || persisted.Address == nil || *persisted.Address != address {
		t.Fatalf("persisted = %+v, err = %v", persisted, err)
	}
	if _, err := service.UpdateAddress(ctx, current.OwnerID, current.ID, 1, address, now.Add(time.Minute)); !errors.Is(err, repositoryDomainEntity.ErrConflict) {
		t.Fatalf("stale update error = %v", err)
	}
	persisted, err = store.GetByID(ctx, current.ID)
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
	client, err := db.NewClient(ctx, "repository-binding-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	store := &Store{Client: client, ChannelID: "binding-channel", SelectedOrganization: (orgdb.Store{OrganizationMember: membershipdb.OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs}).SelectedOrganization}
	owner := "U" + strings.Repeat("1", 32)
	group := "C" + strings.Repeat("2", 32)
	at := time.Now().UTC()
	if err := store.ObserveGroup(ctx, repositoryDomainEntity.GroupObservation{ActorID: owner, GroupID: group, Name: "工程群組", Status: "ACTIVE", EventID: "join", At: at, Users: []string{owner}}); err != nil {
		t.Fatal(err)
	}
	repository, err := store.GetByGroupID(ctx, group)
	if err != nil || repository.OwnerType != repositoryDomainEntity.OwnerUser || repository.OwnerID != owner || repository.Status != "ACTIVE" || repository.InteractionGroupID != group {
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
	page, err := store.Candidates(ctx, owner, "", "")
	if err != nil || len(page.Items) != 1 || page.Items[0].InteractionGroupID != group {
		t.Fatalf("candidate binding projection = %+v, %v", page, err)
	}
	if err := store.ObserveGroup(ctx, repositoryDomainEntity.GroupObservation{GroupID: group, Status: "INACTIVE", EventID: "leave", At: at.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetByGroupID(ctx, group); !errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		t.Fatalf("inactive binding lookup = %v", err)
	}
	persisted, err := store.GetByID(ctx, repository.ID)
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
	client, err := db.NewClient(ctx, "repository-qualification-test")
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
	user := "U" + strings.Repeat("b", 32)
	store := &Store{Client: client, ChannelID: root.ID}
	organizations := orgdb.Store{DB: client, Channel: root.ID, OrganizationMember: membershipdb.OrganizationMember}
	store.FormalOwner = organizations.FormalOwner
	store.OrganizationVisible = organizations.VisibleTo
	service := repositoryapp.Service{Store: store, AddressWriter: store, OwnerAccess: organizations}
	const rid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	repo := root.Collection("repositories").Doc(rid)
	if _, err := repo.Set(ctx, document{ID: rid, OwnerID: org.ID, OwnerType: "ORGANIZATION", Version: 1, Status: "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	if _, err := membershipfixture.Organization(ctx, org, user); err != nil {
		t.Fatal(err)
	}
	qual := root.Collection("memberships").Doc(firestorekey.Encode("organization", org.ID, user))
	if _, err := qual.Set(ctx, map[string]any{"status": "active", "role": "member", "generation": 1, "version": 1}); err != nil {
		t.Fatal(err)
	}
	address, err := repositoryDomainEntity.NewAddress("TW", "", "臺北")
	if err != nil {
		t.Fatal(err)
	}
	member := "U" + strings.Repeat("c", 32)
	if _, err := membershipfixture.SetActive(ctx, org, member, true); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, member, rid); err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateAddress(ctx, member, rid, 1, address, time.Now()); !errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		t.Fatalf("ordinary member address write: %v", err)
	}
	other := "U" + strings.Repeat("d", 32)
	if _, err := membershipfixture.Organization(ctx, root.Collection("organizations").Doc("22222222-2222-4222-8222-222222222222"), other); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, other, rid); !errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		t.Fatal("cross-organization read", err)
	}
	if _, err := service.UpdateAddress(ctx, other, rid, 1, address, time.Now()); !errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		t.Fatal("cross-organization management", err)
	}
	current, err := service.UpdateAddress(ctx, user, rid, 1, address, time.Now())
	if err != nil || current.Version != 2 {
		t.Fatalf("qualified member: %+v %v", current, err)
	}
	if _, err := service.Get(ctx, user, rid); err != nil {
		t.Fatal(err)
	}
	label, err := store.CreateLabel(ctx, current, user, "create-label-receipt", "工程")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RenameLabel(ctx, current, member, label.ID, "工程", "協作"); err != nil {
		t.Fatal(err)
	}
	// The revoking transaction observes the repository version at its serialization point.
	writing := make(chan error, 1)
	go func() {
		_, err := service.UpdateAddress(ctx, user, rid, current.Version, address, time.Now())
		writing <- err
	}()
	var observed int64
	err = client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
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
		if !errors.Is(writeErr, repositoryDomainEntity.ErrNotFound) {
			t.Fatalf("revocation first: %v", writeErr)
		}
	} else if observed != current.Version+1 || writeErr != nil {
		t.Fatalf("address first: version %d, error %v", observed, writeErr)
	}
	before, err := repo.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateAddress(ctx, user, rid, current.Version, address, time.Now()); !errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		t.Fatalf("revoked member: %v", err)
	}
	if _, err := store.CreateLabel(ctx, current, user, "create-label-receipt", "工程"); !errors.Is(err, labels.ErrNotFound) {
		t.Fatalf("revoked replay: %v", err)
	}
	if _, err := store.RenameLabel(ctx, current, user, label.ID, "協作", "已改"); !errors.Is(err, labels.ErrNotFound) {
		t.Fatalf("revoked rename: %v", err)
	}
	snap, err := repo.Collection("labels").Doc(label.ID).Get(ctx)
	persisted, err := decodeLabel(snap, err, rid)
	if err != nil || persisted.Name != "協作" {
		t.Fatalf("denied rename changed label: %+v, %v", persisted, err)
	}
	after, err := repo.Get(ctx)
	if err != nil || !after.UpdateTime.Equal(before.UpdateTime) {
		t.Fatalf("denied write changed repository: %v", err)
	}
}

func TestFirstGroupEventsCommitOneAuthorizedBinding(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "binding-commit-test")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := client.Collection("channels").NewDoc()
	orgs := orgdb.Store{OrganizationMember: membershipdb.OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs, DB: client, Channel: root.ID}
	store := Store{Client: client, ChannelID: root.ID, SelectedOrganization: orgs.SelectedOrganization}
	actor := "U" + strings.Repeat("3", 32)
	org := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	at := time.Now().UTC().Truncate(time.Microsecond)
	event := repositoryDomainEntity.GroupObservation{GroupID: "C" + strings.Repeat("3", 32), ActorID: actor, Status: "ACTIVE", EventID: "first", At: at}
	pref := root.Collection("organizationPreferences").Doc(firestorekey.Digest([]byte(actor)))
	if _, err = pref.Set(ctx, map[string]any{"organizationId": "invalid"}); err != nil {
		t.Fatal(err)
	}
	if err = store.ObserveGroup(ctx, event); err == nil {
		t.Fatal("invalid preference accepted")
	}
	for _, collection := range []string{"repositoryLineBindings", "repositories"} {
		docs, e := root.Collection(collection).Documents(ctx).GetAll()
		if e != nil || len(docs) != 0 {
			t.Fatal("partial group creation", collection, e)
		}
	}
	if _, err = pref.Set(ctx, map[string]any{"organizationId": org}); err != nil {
		t.Fatal(err)
	}
	if _, err = membershipfixture.Organization(ctx, root.Collection("organizations").Doc(org), actor); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, id := range []string{"first", "concurrent"} {
		go func() { attempt := event; attempt.EventID = id; results <- store.ObserveGroup(ctx, attempt) }()
	}
	for range 2 {
		if err = <-results; err != nil {
			t.Fatal(err)
		}
	}
	item, err := store.GetByGroupID(ctx, event.GroupID)
	if err != nil || item.OwnerID != org {
		t.Fatal(item, err)
	}
	docs, err := root.Collection("repositories").Documents(ctx).GetAll()
	if err != nil || len(docs) != 1 {
		t.Fatal("duplicate repositories", err)
	}
	if _, err = membershipfixture.SetActive(ctx, root.Collection("organizations").Doc(org), actor, false); err != nil {
		t.Fatal(err)
	}
	event.GroupID = "C" + strings.Repeat("4", 32)
	if err = store.ObserveGroup(ctx, event); err != nil {
		t.Fatal(err)
	}
	item, err = store.GetByGroupID(ctx, event.GroupID)
	if err != nil || item.OwnerID != actor {
		t.Fatal("stale preference selected", item, err)
	}
}

func TestDepartureBeforeFirstActivity(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "binding-ordering-test")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := client.Collection("channels").NewDoc()
	s := Store{Client: client, ChannelID: root.ID, SelectedOrganization: (orgdb.Store{OrganizationMember: membershipdb.OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs}).SelectedOrganization}
	at := time.Now().UTC().Truncate(time.Microsecond)
	event := repositoryDomainEntity.GroupObservation{ActorID: "U" + strings.Repeat("3", 32), GroupID: "C" + strings.Repeat("4", 32)}
	for _, step := range []struct {
		offset     time.Duration
		status, id string
	}{{0, "INACTIVE", "leave"}, {0, "INACTIVE", "leave"}, {-time.Second, "ACTIVE", "old"}, {0, "ACTIVE", "tie"}} {
		event.At, event.Status, event.EventID = at.Add(step.offset), step.status, step.id
		if err := s.ObserveGroup(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	docs, err := root.Collection("repositories").Documents(ctx).GetAll()
	if err != nil || len(docs) != 0 {
		t.Fatal("earlier activity created a repository", len(docs), err)
	}
	event.At, event.EventID = at.Add(time.Second), "rejoined"
	if err := s.ObserveGroup(ctx, event); err != nil {
		t.Fatal(err)
	}
	item, err := s.GetByGroupID(ctx, event.GroupID)
	if err != nil || item.OwnerID != event.ActorID {
		t.Fatal(item, err)
	}
}
