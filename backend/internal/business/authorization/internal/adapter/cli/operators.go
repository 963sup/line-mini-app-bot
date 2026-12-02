package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/adapter/firestore"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
)

func RunGroupBindingAdmin(flags *flag.FlagSet, args []string, output io.Writer) error {
	project := flags.String("project", "", "Firestore project")
	channel := flags.String("channel", "", "channel document ID")
	group := flags.String("group", "", "verified LINE GroupID")
	var c authorizationdomain.OperatorChange
	flags.StringVar(&c.Action, "action", "inspect", "inspect, nominate or revoke")
	flags.StringVar(&c.User, "user", "", "verified platform UserID")
	flags.StringVar(&c.Expected, "expected", "", "revision from inspect")
	flags.StringVar(&c.Ticket, "ticket", "", "operator verification record reference")
	flags.StringVar(&c.Request, "request", "", "unique change UUID")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *project == "" || *channel == "" || strings.Contains(*channel, "/") || !lineid.ValidGroup(*group) {
		return errors.New("provide project, channel and a valid LINE GroupID")
	}
	if c.Action != "inspect" {
		if err := c.Validate(); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := firestore.NewClient(ctx, *project)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	store := authorizationdb.Store{DB: db, Channel: *channel}
	if c.Action != "inspect" {
		return store.ChangeOperator(ctx, *group, c)
	}
	revision, user, err := store.InspectOperator(ctx, *group)
	if err != nil {
		return err
	}
	if revision == "none" {
		_, err = fmt.Fprintln(output, "revision=none")
	} else {
		_, err = fmt.Fprintf(output, "revision=%s user=%s\n", revision, user)
	}
	return err
}
