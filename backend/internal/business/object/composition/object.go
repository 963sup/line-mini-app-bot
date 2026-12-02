// Package composition assembles Object's storage, transports and delivery adapters.
package composition

import (
	"context"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/object"
	db "github.com/963sup/line-mini-app-bot/internal/business/object/internal/adapter/firestore"
	routes "github.com/963sup/line-mini-app-bot/internal/business/object/internal/adapter/http"
	documenthttp "github.com/963sup/line-mini-app-bot/internal/business/object/internal/adapter/http/document"
	objectline "github.com/963sup/line-mini-app-bot/internal/business/object/internal/adapter/line"
	objectmessages "github.com/963sup/line-mini-app-bot/internal/business/object/internal/adapter/messaging"
	candidateai "github.com/963sup/line-mini-app-bot/internal/business/object/internal/adapter/openai"
	"github.com/963sup/line-mini-app-bot/internal/business/object/internal/adapter/poppler"
	app "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application"
	command "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/command"
	document "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/document"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"google.golang.org/api/pubsub/v1"
)

type Dependencies struct {
	ResolveScope                  func(context.Context, string, string) (repository.ContentScope, error)
	AllowsRepository              func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	CheckSpaceAssignment          func(*firestore.Transaction, *firestore.DocumentRef, string) error
	QueueQuantityEvents           bool
	DocumentAPIKey, DocumentModel string
}

type scopeResolver func(context.Context, string, string) (repository.ContentScope, error)

func (r scopeResolver) ContentScope(ctx context.Context, actor, id string) (repository.ContentScope, error) {
	return r(ctx, actor, id)
}

type Objects struct {
	service app.Service
}

func New(client *firestore.Client, channel string, d Dependencies) *Objects {
	store := &db.Store{CheckSpaceAssignment: d.CheckSpaceAssignment, AllowsRepository: d.AllowsRepository, QueueQuantityEvents: d.QueueQuantityEvents, Client: client, ChannelID: channel}
	o := &Objects{service: app.Service{Store: store, QuantityHistory: store, Templates: store, PersonalTemplates: store}}
	if d.ResolveScope != nil {
		o.service.Repositories = scopeResolver(d.ResolveScope)
	}
	if d.DocumentAPIKey != "" && d.DocumentModel != "" {
		client := openai.NewClient(option.WithAPIKey(d.DocumentAPIKey), option.WithBaseURL("https://api.openai.com/v1/"), option.WithMaxRetries(0), option.WithHTTPClient(&http.Client{
			Transport: httptransport.TraceTransport{}, Timeout: 2 * time.Minute,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}))
		extractor := &candidateai.Extractor{Responses: client.Responses, Model: d.DocumentModel}
		preparation := &document.Preparation{Extract: extractor, Text: &poppler.Extractor{}, Procedures: extractor}
		o.service.CandidatePreparer, o.service.TemplatePreparer = preparation, preparation
	}
	return o
}

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

func Register(mux *http.ServeMux, o *Objects, auth Authenticator) {
	var service *app.Service
	if o != nil {
		service = &o.service
	}
	routes.Register(mux, service, auth)
}

func RegisterDocumentHTTP(mux *http.ServeMux, auth Authenticator) {
	documenthttp.Register(mux, &document.DocumentTextService{Extractor: &poppler.Extractor{}}, auth)
}

func LINEHandler(appURL string) linetransport.Handler { return objectline.Handler(appURL) }

func QuantityDelivery(client *firestore.Client, channel string, publisher *pubsub.Service, topic string) func(context.Context) error {
	store := &db.Store{Client: client, ChannelID: channel}
	p := objectmessages.Publisher{Client: publisher, Topic: topic}
	return func(ctx context.Context) error { return command.DeliverQuantityEvents(ctx, store, p.Publish) }
}

func ReferenceName(tx *firestore.Transaction, channel *firestore.DocumentRef, repositoryID, id string) (string, error) {
	return db.ReferenceName(tx, channel, repositoryID, id)
}

func ProjectReference(tx *firestore.Transaction, channel *firestore.DocumentRef, repositoryID, id string) (object.ReferenceSnapshot, error) {
	return db.ProjectReference(tx, channel, repositoryID, id)
}

func (o *Objects) Create(ctx context.Context, actor, repositoryID, key string, content object.Content) (object.Object, error) {
	return o.service.Create(ctx, actor, repositoryID, key, content)
}

func (o *Objects) Update(ctx context.Context, actor, repositoryID, id string, input object.Update) (object.Object, error) {
	return o.service.Update(ctx, actor, repositoryID, id, input)
}

func (o *Objects) CreateTemplate(ctx context.Context, actor, repositoryID, key string, input object.TemplateCreation) (object.Template, error) {
	return o.service.CreateTemplate(ctx, actor, repositoryID, key, input)
}

func (o *Objects) GetTemplate(ctx context.Context, actor, repositoryID, id string) (object.Template, error) {
	return o.service.GetTemplate(ctx, actor, repositoryID, id)
}
