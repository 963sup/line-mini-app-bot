package line

import (
	repositoryApplication "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	transport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type observerStore struct {
	name               string
	lookupErr, saveErr error
	lookups            int
	saved              []repositoryDomainEntity.GroupObservation
	personal           []repositoryDomainEntity.PersonalObservation
}

func (s *observerStore) ObserveGroup(_ context.Context, o repositoryDomainEntity.GroupObservation) error {
	s.saved = append(s.saved, o)
	return s.saveErr
}

func (s *observerStore) ObservePersonal(_ context.Context, o repositoryDomainEntity.PersonalObservation) error {
	s.personal = append(s.personal, o)
	return s.saveErr
}

func (s *observerStore) GetByGroupID(context.Context, string) (repositoryDomainEntity.Repository, error) {
	s.lookups++
	return repositoryDomainEntity.Repository{OwnerType: repositoryDomainEntity.OwnerUser, OwnerID: "U" + strings.Repeat("1", 32), Name: s.name}, s.lookupErr
}

func TestActorlessJoinRecordsChat(t *testing.T) {
	group := transport.GroupEvent{GroupID: "C" + strings.Repeat("a", 32), Kind: transport.GroupBotJoined, At: time.Now(), EventID: "join"}
	store := &observerStore{saveErr: errors.New("failed")}
	observer := Observer{Bindings: &repositoryApplication.Bindings{Store: store}}
	if err := observer.Observe(t.Context(), nil, &group); err != store.saveErr || len(store.saved) != 1 || store.saved[0].GroupID != group.GroupID || store.saved[0].Status != "ACTIVE" {
		t.Fatal(store.saved, err)
	}
}

func TestFollowCreatesPersonalRepositoryObservation(t *testing.T) {
	owner := "U" + strings.Repeat("1", 32)
	store := &observerStore{}
	observer := Observer{Bindings: &repositoryApplication.Bindings{Store: store}}
	event := webhook.FollowEvent{Source: webhook.UserSource{UserId: owner}, Mode: "active", Timestamp: 123, WebhookEventId: "follow"}
	err := observer.Observe(context.Background(), event, nil)
	if err != nil || len(store.personal) != 1 {
		t.Fatalf("follow: %v %v", store.personal, err)
	}
	saved := store.personal[0]
	if saved.OwnerID != owner || store.lookups != 0 {
		t.Fatal(saved)
	}
}
