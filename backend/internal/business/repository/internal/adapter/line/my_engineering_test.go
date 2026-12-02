package line

import (
	"context"
	"strings"
	"testing"

	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	repositoryport "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/port"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type engineeringCatalog struct {
	repositoryport.Store
}

func (engineeringCatalog) ListVisible(_ context.Context, user, cursor, _ string) (repositorydto.Page, error) {
	if user != "member" {
		return repositorydto.Page{}, repositoryentity.ErrNotFound
	}
	return repositorydto.Page{Items: []repositoryentity.Repository{{ID: strings.Repeat("a", 32), OwnerType: repositoryentity.OwnerOrganization, OwnerID: "11111111-1111-4111-8111-111111111111", Name: "工程 A", Status: "ACTIVE"}}}, nil
}

func (engineeringCatalog) CanAccessOrganization(_ context.Context, owner, user string) (bool, error) {
	return owner == "11111111-1111-4111-8111-111111111111" && user == "member", nil
}

func TestMyEngineeringUsesPrivateIdentityAndCurrentMembership(t *testing.T) {
	svc := &repoapp.Service{Store: engineeringCatalog{}}
	msg := webhook.MessageEvent{Mode: "active", ReplyToken: "token", Source: webhook.UserSource{UserId: "member"}, Message: webhook.TextMessageContent{Text: "我的工程"}}
	reply, handled, err := EngineeringHandler("https://example.org", svc).Handle(context.Background(), msg)
	if err != nil || !handled {
		t.Fatal(err, handled)
	}
	message := reply.Message.(*messaging_api.TemplateMessage)
	columns := message.Template.(*messaging_api.CarouselTemplate).Columns
	if len(columns) != 1 || columns[0].Text != "工程 A" {
		t.Fatal(columns)
	}
	msg.Source = webhook.GroupSource{GroupId: "A", UserId: "member"}
	if _, handled, err = EngineeringHandler("https://example.org", nil).Handle(context.Background(), msg); handled || err != nil {
		t.Fatal("group request handled", handled, err)
	}
}
