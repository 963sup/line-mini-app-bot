package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

type bindingStore struct {
	group     repositoryentity.GroupObservation
	err       error
	linked    repositoryentity.Repository
	lookupErr error
}

func (s *bindingStore) ObserveGroup(_ context.Context, observation repositoryentity.GroupObservation) error {
	s.group = observation
	return s.err
}

func (s *bindingStore) GetByGroupID(context.Context, string) (repositoryentity.Repository, error) {
	return s.linked, s.lookupErr
}

func TestLinkedRepositoryID(t *testing.T) {
	store := &bindingStore{linked: repositoryentity.Repository{ID: "linked"}}
	service := Bindings{Store: store}
	if id, err := service.LinkedRepositoryID(t.Context(), "group"); id != "linked" || err != nil {
		t.Fatalf("linked: %q %v", id, err)
	}
	store.lookupErr = repositoryentity.ErrNotFound
	if id, err := service.LinkedRepositoryID(t.Context(), "group"); id != "" || err != nil {
		t.Fatalf("unlinked: %q %v", id, err)
	}
	store.lookupErr = repositoryentity.ErrUnavailable
	if _, err := service.LinkedRepositoryID(t.Context(), "group"); !errors.Is(err, repositoryentity.ErrUnavailable) {
		t.Fatalf("lookup failure: %v", err)
	}
}

func TestBindingPassesChatAndStoreFailure(t *testing.T) {
	want := errors.New("store unavailable")
	store := &bindingStore{err: want}
	service := Bindings{Store: store}
	group := "C" + strings.Repeat("a", 32)
	if err := service.ObserveGroup(t.Context(), group, "ACTIVE", "join", time.Now(), nil); !errors.Is(err, want) || store.group.GroupID != group {
		t.Fatal(store.group, err)
	}
}
