package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type bindingStore struct {
	group repositoryDomainEntity.GroupObservation
	err   error
}

func (*bindingStore) ObservePersonal(context.Context, repositoryDomainEntity.PersonalObservation) error {
	return nil
}

func (s *bindingStore) ObserveGroup(_ context.Context, observation repositoryDomainEntity.GroupObservation) error {
	s.group = observation
	return s.err
}

func (*bindingStore) GetByGroupID(context.Context, string) (repositoryDomainEntity.Repository, error) {
	return repositoryDomainEntity.Repository{}, repositoryDomainEntity.ErrNotFound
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
