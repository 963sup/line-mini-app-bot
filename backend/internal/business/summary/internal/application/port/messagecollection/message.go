package messagecollection

import (
	"context"
	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
)

// Store retains messages and invalidates summaries when a source is withdrawn.
// Editing remains an optional capability of the storage adapter.
type Store interface {
	Collect(context.Context, string, summarycontract.Message) error
	Unsend(context.Context, string, string) error
}
