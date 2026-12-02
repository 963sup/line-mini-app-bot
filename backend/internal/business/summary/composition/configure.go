package composition

import (
	"context"
	"fmt"
	"github.com/963sup/line-mini-app-bot/internal/platform/googleoidc"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"

	"cloud.google.com/go/firestore"

	summaryline "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/adapter/line"
	"github.com/963sup/line-mini-app-bot/internal/business/summary/internal/adapter/messaging/cloudtasks"
	"github.com/963sup/line-mini-app-bot/internal/business/summary/internal/adapter/summarizer"

	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	"golang.org/x/oauth2/google"
)

type Settings struct {
	Provider, Key, Model, Queue, Target, Email string
}

func Configure(ctx context.Context, mux *http.ServeMux, bot *lineplatform.Messaging, channel string, firestoreConfigured bool, getFirestore func() (*firestore.Client, error), settings Settings) (*Summary, func(context.Context) error, error) {
	provider, key, model := settings.Provider, settings.Key, settings.Model
	queue, target, email := settings.Queue, settings.Target, settings.Email
	if provider == "" && key == "" && model == "" && queue == "" && target == "" && email == "" {
		return nil, nil, nil
	}
	if key == "" || !regexp.MustCompile(`^[A-Za-z0-9.-]+$`).MatchString(model) || !regexp.MustCompile(`^projects/[a-z0-9-]+/locations/[a-z0-9-]+/queues/[A-Za-z0-9_-]+$`).MatchString(queue) || email == "" || !firestoreConfigured || (channel == "" || strings.Trim(channel, "0123456789") != "") {
		return nil, nil, fmt.Errorf("incomplete or invalid summary configuration")
	}
	u, e := url.Parse(target)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "/internal/summary" {
		return nil, nil, fmt.Errorf("SUMMARY_TASK_URL must be the HTTPS /internal/summary URL")
	}
	modelClient := &http.Client{Transport: httptransport.TraceTransport{}, Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	modelAdapter, err := summarizer.New(provider, key, model, modelClient)
	if err != nil {
		return nil, nil, err
	}
	db, e := getFirestore()
	if e != nil {
		return nil, nil, e
	}
	auth, e := google.DefaultClient(ctx, "https://www.googleapis.com/auth/cloud-platform")
	if e != nil {
		return nil, nil, e
	}
	auth.Timeout = 4 * time.Second
	auth.CheckRedirect = modelClient.CheckRedirect
	if bot == nil {
		return nil, nil, fmt.Errorf("summary requires a LINE messaging token")
	}
	s := New(db, channel, Dependencies{Model: modelAdapter, Sender: summaryline.SummaryDelivery{Bot: bot},
		Queue: &cloudtasks.Queue{Client: auth, Name: queue, URL: target, ServiceAccount: email}})
	mux.HandleFunc("POST /internal/summary", s.Worker(&googleoidc.Verifier{Audience: target, Email: email}))
	return s, func(ctx context.Context) error { return s.RecoverPending(ctx, s.Run) }, nil
}
