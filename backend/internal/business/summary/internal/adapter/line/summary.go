// Package line composes collection and summarization at the shared LINE entry point.
package line

import (
	collectionport "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/application/port/messagecollection"
	summarizationport "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/application/port/summarization"
)

type Store interface {
	collectionport.Store
	summarizationport.JobCreationStore
}

type Summary struct {
	Store Store
	Queue summarizationport.Queue
}
