// Command room-operator records independently verified room nominations using operator IAM.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	account "github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
	"os"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type change struct{ action, user, expected, ticket, request string }

func apply(ctx context.Context, db *firestore.Client, grant *firestore.DocumentRef, c change) error {
	audit := grant.Collection("operatorChanges").Doc(c.request)
	return db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		prior, err := tx.Get(audit)
		if err == nil {
			d := prior.Data()
			if d["action"] == c.action && d["userId"] == c.user && d["expected"] == c.expected && d["ticket"] == c.ticket {
				return nil
			}
			return errors.New("request ID already used with different arguments")
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		doc, err := tx.Get(grant)
		version, before := "none", ""
		if err == nil {
			version = doc.UpdateTime.UTC().Format(time.RFC3339Nano)
			before, _ = doc.Data()["userId"].(string)
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		if c.expected != version {
			return errors.New("nomination changed; inspect its current revision")
		}
		if c.action == "revoke" {
			if version == "none" {
				return errors.New("no nomination to revoke")
			}
			err = tx.Delete(grant)
		} else {
			err = tx.Set(grant, map[string]any{"userId": c.user, "requestId": c.request})
		}
		if err != nil {
			return err
		}
		return tx.Create(audit, map[string]any{"action": c.action, "userId": c.user, "previousUserId": before, "expected": c.expected, "ticket": c.ticket, "at": firestore.ServerTimestamp})
	})
}
func run() error {
	project := flag.String("project", "", "Firestore project")
	channel := flag.String("channel", "", "channel document ID")
	group := flag.String("group", "", "verified LINE GroupID")
	var c change
	flag.StringVar(&c.action, "action", "inspect", "inspect, nominate or revoke")
	flag.StringVar(&c.user, "user", "", "verified LINE user ID")
	flag.StringVar(&c.expected, "expected", "", "revision from inspect")
	flag.StringVar(&c.ticket, "ticket", "", "operator verification record reference")
	flag.StringVar(&c.request, "request", "", "unique change UUID")
	flag.Parse()
	if *project == "" || *channel == "" || strings.Contains(*channel, "/") || !lineid.ValidGroup(*group) {
		return errors.New("provide project, channel and a valid LINE GroupID")
	}
	if c.action != "inspect" {
		id, err := uuid.Parse(c.request)
		if err != nil || id == uuid.Nil || id.String() != c.request || c.expected == "" || strings.TrimSpace(c.ticket) == "" {
			return errors.New("provide expected revision, ticket and change UUID")
		}
		if !(c.action == "nominate" && account.ValidUserID(c.user) || c.action == "revoke" && c.user == "") {
			return errors.New("choose nominate with a valid user, or revoke without a user")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := firestore.NewClient(ctx, *project)
	if err != nil {
		return err
	}
	defer db.Close()
	grant := db.Collection("channels").Doc(*channel).Collection("lineGroupSetupOperators").Doc(*group)
	if c.action != "inspect" {
		return apply(ctx, db, grant, c)
	}
	snap, err := grant.Get(ctx)
	if status.Code(err) == codes.NotFound {
		fmt.Println("revision=none")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("revision=%s user=%s\n", snap.UpdateTime.UTC().Format(time.RFC3339Nano), snap.Data()["userId"])
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
