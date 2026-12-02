package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	repositoryport "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/port"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

type candidatePage struct {
	repositoryport.Store
	repositorydto.Page
}

func (p candidatePage) ListVisible(_ context.Context, user, cursor, owner string) (repositorydto.Page, error) {
	page := repositorydto.Page{NextCursor: p.NextCursor}
	for _, r := range p.Items {
		if r.Status == "ACTIVE" && r.OwnerID == user && r.OwnerID == owner {
			page.Items = append(page.Items, r)
		}
	}
	return page, nil
}

func TestListForOwnerPreservesAuthorizationAndContinuation(t *testing.T) {
	user := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	service := Service{Store: candidatePage{Page: repositorydto.Page{Items: []repositoryentity.Repository{
		{ID: "group", OwnerType: repositoryentity.OwnerUser, OwnerID: user, Status: "ACTIVE"}, {ID: "inactive", OwnerType: repositoryentity.OwnerUser, OwnerID: user, Status: "INACTIVE"}, {ID: "personal", OwnerType: repositoryentity.OwnerUser, OwnerID: user, Status: "ACTIVE"},
	}, NextCursor: "more"}}}
	page, err := service.List(t.Context(), user, "", user)
	if err != nil || len(page.Items) != 2 || page.Items[0].ID != "group" || page.Items[1].ID != "personal" || page.NextCursor != "more" {
		t.Fatalf("unexpected page: %+v, %v", page, err)
	}
	page, err = service.List(t.Context(), "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "", user)
	if err != nil || len(page.Items) != 0 || page.NextCursor != "more" {
		t.Fatalf("unexpected page for another actor: %+v, %v", page, err)
	}
}

type singleRepository struct {
	repositoryport.Store
	item    repositoryentity.Repository
	updated repositoryentity.Repository
}

func (s singleRepository) GetVisible(context.Context, string, string) (repositoryentity.Repository, error) {
	if s.item.Status != "ACTIVE" {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	return s.item, nil
}

func (s *singleRepository) RunAddressChange(_ context.Context, _, _ string, change repositoryport.AddressChange) (repositoryentity.Repository, error) {
	updated, err := change(s.item)
	if err == nil {
		s.updated = updated
	}
	return updated, err
}

func TestGetRejectsInactiveRepositoryForItsOwner(t *testing.T) {
	item := repositoryentity.Repository{ID: strings.Repeat("a", 32), OwnerType: repositoryentity.OwnerUser, OwnerID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", Status: "INACTIVE"}
	service := Service{Store: singleRepository{item: item}}
	if _, err := service.Get(t.Context(), item.OwnerID, item.ID); !errors.Is(err, repositoryentity.ErrNotFound) {
		t.Fatalf("inactive repository: got %v, want not found", err)
	}
}

func TestUpdateAddressUsesAuthorizedRepositoryAndVersion(t *testing.T) {
	owner := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	item := repositoryentity.Repository{ID: strings.Repeat("a", 32), OwnerType: repositoryentity.OwnerUser, OwnerID: owner, Status: "ACTIVE", Version: 3}
	store := &singleRepository{item: item}
	service := Service{Store: store, AddressWriter: store}
	address, err := repositoryentity.NewAddress(" tw ", " 100 ", " 臺北市中正區 ")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := service.UpdateAddress(t.Context(), owner, item.ID, item.Version, address, time.Now().UTC())
	if err != nil || updated.Version != 4 || updated.Address == nil || updated.Address.CountryCode != "TW" || store.updated.Address == nil {
		t.Fatalf("updated = %+v, persisted = %+v, err = %v", updated, store.updated, err)
	}
	if _, err := service.UpdateAddress(t.Context(), owner, item.ID, item.Version-1, address, time.Now().UTC()); !errors.Is(err, repositoryentity.ErrConflict) {
		t.Fatalf("stale update = %v", err)
	}
}
