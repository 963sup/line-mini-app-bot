package bootstrap

import (
	"fmt"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/adapter/firestore"
	labeldb "github.com/963sup/line-mini-app-bot/internal/business/label/adapter/firestore"
	milestonedb "github.com/963sup/line-mini-app-bot/internal/business/milestone/adapter/firestore"
	wikidb "github.com/963sup/line-mini-app-bot/internal/business/wiki/adapter/firestore"
	"net/http"
	"os"
	"time"

	documentapp "github.com/963sup/line-mini-app-bot/internal/business/object/application/document"

	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"

	"cloud.google.com/go/firestore"
	discussiondb "github.com/963sup/line-mini-app-bot/internal/business/discussion/adapter/firestore"
	discussionapp "github.com/963sup/line-mini-app-bot/internal/business/discussion/application"
	issuedb "github.com/963sup/line-mini-app-bot/internal/business/issue/adapter/firestore"
	issueapplication "github.com/963sup/line-mini-app-bot/internal/business/issue/application"
	labelapp "github.com/963sup/line-mini-app-bot/internal/business/label/application"
	milestoneapp "github.com/963sup/line-mini-app-bot/internal/business/milestone/application"
	objectdb "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/firestore"
	candidateai "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/openai"
	"github.com/963sup/line-mini-app-bot/internal/business/object/adapter/poppler"
	objectapp "github.com/963sup/line-mini-app-bot/internal/business/object/application"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/firestore"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	spacestore "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore/space"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	repositoryApplicationSpace "github.com/963sup/line-mini-app-bot/internal/business/repository/application/space"
	repostats "github.com/963sup/line-mini-app-bot/internal/business/repository/application/statistics"
	wikiapp "github.com/963sup/line-mini-app-bot/internal/business/wiki/application"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

func newIssues(labels *labeldb.Store, milestones *milestonedb.Store, repositories *repoapp.Service, store *repodb.Store) *issueapplication.Service {
	if store == nil {
		return nil
	}
	return issueapplication.New(repositories, &issuedb.Store{RepositoryWritable: store.CanContribute, Client: store.Client, ChannelID: store.ChannelID, Numbers: store, Labels: labels, Milestones: milestones})
}

func newLabels(repositories *repoapp.Service, store *labeldb.Store) *labelapp.Service {
	if store == nil {
		return nil
	}
	return &labelapp.Service{Repositories: repositories, Store: store}
}

func newDiscussions(labels *labeldb.Store, repositories *repoapp.Service, store *repodb.Store) *discussionapp.Service {
	if store == nil {
		return nil
	}
	return discussionapp.New(repositories, &discussiondb.Store{RepositoryWritable: store.CanContribute, Client: store.Client, ChannelID: store.ChannelID, Numbers: store, Labels: labels})
}

func newRepositories(firestoreConfigured bool, getFirestore func() (*firestore.Client, error), channel string, ownerAccess *orgdb.Store) (*repoapp.Service, *repodb.Store, error) {
	if !firestoreConfigured || channel == "" || ownerAccess == nil {
		return nil, nil, nil
	}
	client, err := getFirestore()
	if err != nil {
		return nil, nil, fmt.Errorf("cannot initialize repository database")
	}
	projects := &projectdb.Store{Client: client, ChannelID: channel}
	store := &repodb.Store{ConsumeBinding: authorizationdb.ConsumeBinding, FormalOwner: ownerAccess.FormalOwner, OrganizationVisible: ownerAccess.VisibleTo, Client: client, ChannelID: channel, CountIssues: issuedb.CountRepositoryIssues, CountDiscussions: discussiondb.CountRepositoryDiscussions, CountMilestones: milestonedb.CountRepositoryMilestones, CountProjects: projects.CountRepositoryProjects}
	return &repoapp.Service{Store: store, Governance: store, AddressWriter: store, OwnerAccess: ownerAccess}, store, nil
}

func newMilestones(r *repoapp.Service, store *milestonedb.Store) *milestoneapp.Service {
	if store == nil {
		return nil
	}
	return &milestoneapp.Service{Repositories: r, Store: store}
}

func newStatistics(r *repoapp.Service, store *repodb.Store) *repostats.Service {
	if store == nil {
		return nil
	}
	return &repostats.Service{Repositories: r, Store: store}
}

func newObjects(r *repoapp.Service, store *repodb.Store) *objectapp.Service {
	if store == nil {
		return nil
	}
	objects := &objectdb.Store{CheckSpaceAssignment: spacestore.CheckAssignment, RepositoryWritable: store.CanContribute, QueueQuantityEvents: os.Getenv("OBJECT_QUANTITY_PUBSUB_TOPIC") != "", Client: store.Client, ChannelID: store.ChannelID}
	service := &objectapp.Service{QuantityHistory: objects, Templates: objects, PersonalTemplates: objects, Repositories: r, Store: objects}
	if key, model := os.Getenv("OPENAI_API_KEY"), os.Getenv("AI_DOCUMENT_MODEL"); key != "" && model != "" {
		client := openai.NewClient(option.WithAPIKey(key), option.WithBaseURL("https://api.openai.com/v1/"), option.WithMaxRetries(0), option.WithHTTPClient(&http.Client{Transport: httptransport.TraceTransport{}, Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}))
		extractor := &candidateai.Extractor{Responses: client.Responses, Model: model}
		bridge := &documentapp.Preparation{Extract: extractor, Text: &poppler.Extractor{}, Procedures: extractor}
		service.CandidatePreparer = bridge
		service.TemplatePreparer = bridge
	}
	return service
}

func newRepositorySpaces(r *repoapp.Service, store *repodb.Store) *repositoryApplicationSpace.Service {
	if store == nil {
		return nil
	}
	return &repositoryApplicationSpace.Service{Repositories: r, Store: &spacestore.Store{RepositoryWritable: store.CanContribute, Client: store.Client, ChannelID: store.ChannelID}}
}

func newWiki(repositories *repoapp.Service, store *wikidb.Store) *wikiapp.Service {
	if store == nil {
		return nil
	}
	return &wikiapp.Service{Repositories: repositories, Store: store}
}

func contentStores(store *repodb.Store) (*labeldb.Store, *milestonedb.Store, *wikidb.Store) {
	if store == nil {
		return nil, nil, nil
	}
	return &labeldb.Store{Client: store.Client, ChannelID: store.ChannelID, CanContribute: store.CanContribute},
		&milestonedb.Store{Client: store.Client, ChannelID: store.ChannelID, CanContribute: store.CanContribute, CountIssues: issuedb.CountRepositoryIssues},
		&wikidb.Store{Client: store.Client, ChannelID: store.ChannelID, CanContribute: store.CanContribute}
}
