package bootstrap

import (
	"context"
	"net/http"
	"os"

	"cloud.google.com/go/firestore"
	summarycomposition "github.com/963sup/line-mini-app-bot/internal/business/summary/composition"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
)

func configureSummary(ctx context.Context, mux *http.ServeMux, bot *lineplatform.Messaging, channel string, firestoreConfigured bool, getFirestore func() (*firestore.Client, error)) (*summarycomposition.Summary, func(context.Context) error, error) {
	provider := os.Getenv("SUMMARY_PROVIDER")
	keyName := "GEMINI_API_KEY"
	if provider == "openai" {
		keyName = "OPENAI_API_KEY"
	}
	return summarycomposition.Configure(ctx, mux, bot, channel, firestoreConfigured, getFirestore, summarycomposition.Settings{
		Provider: provider, Key: os.Getenv(keyName), Model: os.Getenv("SUMMARY_MODEL"), Queue: os.Getenv("SUMMARY_TASK_QUEUE"),
		Target: os.Getenv("SUMMARY_TASK_URL"), Email: os.Getenv("SUMMARY_TASK_SERVICE_ACCOUNT"),
	})
}
