// Package composition assembles the Authorization HTTP and operator entry points.
package composition

import (
	"context"
	"flag"
	"io"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/adapter/cli"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/adapter/firestore"
	authorizationhttp "github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/adapter/http"
	"github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/application"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
)

func RegisterRoomApprovals(mux *http.ServeMux, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, db *firestore.Client, channel string, verify func(context.Context, string, string) (bool, error)) {
	var approvals *application.RoomApprovals
	if verify != nil {
		approvals = &application.RoomApprovals{Record: NewBindingRecorder(db, channel), IsMember: verify}
	}
	httpapi.RegisterRoomApprovals(mux, authorizationhttp.Handler{Auth: auth, Approvals: approvals})
}

func NewBindingRecorder(db *firestore.Client, channel string) func(context.Context, authorization.Binding, string) error {
	return (authorizationdb.Store{DB: db, Channel: channel}).Record
}

func ConsumeBinding(tx *firestore.Transaction, root *firestore.DocumentRef, binding authorization.Binding, updated time.Time, verified string) error {
	return authorizationdb.ConsumeBinding(tx, root, binding, updated, verified)
}

func DirectNomination(tx *firestore.Transaction, root *firestore.DocumentRef, group, actor string) (func() error, error) {
	return authorizationdb.DirectNomination(tx, root, group, actor)
}

func RunGroupBindingAdmin(flags *flag.FlagSet, args []string, output io.Writer) error {
	return cli.RunGroupBindingAdmin(flags, args, output)
}
