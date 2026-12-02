package line

import (
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type observerStore struct {
	name               string
	lookupErr, saveErr error
	lookups            int
	saved              []repositoryentity.GroupObservation
}

func (s *observerStore) ObserveGroup(_ context.Context, o repositoryentity.GroupObservation) error {
	s.saved = append(s.saved, o)
	return s.saveErr
}

func (s *observerStore) GetByGroupID(context.Context, string) (repositoryentity.Repository, error) {
	s.lookups++
	return repositoryentity.Repository{OwnerType: repositoryentity.OwnerUser, OwnerID: "11111111-1111-4111-8111-111111111111", Name: s.name}, s.lookupErr
}

func TestActorlessJoinRecordsChat(t *testing.T) {
	group := linetransport.GroupEvent{GroupID: "C" + strings.Repeat("a", 32), Kind: linetransport.GroupBotJoined, At: time.Now(), EventID: "join"}
	store := &observerStore{saveErr: errors.New("failed")}
	observer := Observer{Bindings: &repoapp.Bindings{Store: store}}
	if err := observer.Observe(t.Context(), nil, &group); err != store.saveErr || len(store.saved) != 1 || store.saved[0].GroupID != group.GroupID || store.saved[0].Status != "ACTIVE" {
		t.Fatal(store.saved, err)
	}
}

func TestFollowLeavesRepositoryStateUntouched(t *testing.T) {
	owner := "11111111-1111-4111-8111-111111111111"
	store := &observerStore{}
	observer := Observer{Bindings: &repoapp.Bindings{Store: store}}
	event := webhook.FollowEvent{Source: webhook.UserSource{UserId: owner}, Mode: "active", Timestamp: 123, WebhookEventId: "follow"}
	err := observer.Observe(context.Background(), event, nil)
	if err != nil || len(store.saved) != 0 || store.lookups != 0 {
		t.Fatalf("follow caused a repository operation: %+v, %v", store, err)
	}
}
