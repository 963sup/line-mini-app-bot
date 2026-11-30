// Command group-binding-admin inspects and manages Authorization nominations
// for LINE group resource binding using operator IAM.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/adapter/firestore"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
)

func run() error {
	project := flag.String("project", "", "Firestore project")
	channel := flag.String("channel", "", "channel document ID")
	group := flag.String("group", "", "verified LINE GroupID")
	var c authorizationdomain.OperatorChange
	flag.StringVar(&c.Action, "action", "inspect", "inspect, nominate or revoke")
	flag.StringVar(&c.User, "user", "", "verified platform UserID")
	flag.StringVar(&c.Expected, "expected", "", "revision from inspect")
	flag.StringVar(&c.Ticket, "ticket", "", "operator verification record reference")
	flag.StringVar(&c.Request, "request", "", "unique change UUID")
	flag.Parse()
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
	defer db.Close()
	store := authorizationdb.Store{DB: db, Channel: *channel}
	if c.Action != "inspect" {
		return store.ChangeOperator(ctx, *group, c)
	}
	revision, user, err := store.InspectOperator(ctx, *group)
	if err != nil {
		return err
	}
	if revision == "none" {
		fmt.Println("revision=none")
	} else {
		fmt.Printf("revision=%s user=%s\n", revision, user)
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
