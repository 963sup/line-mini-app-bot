package bootstrap

import (
	"context"
	"errors"
	"os"

	audit "github.com/963sup/line-mini-app-bot/internal/business/audit/composition"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
)

func PurgeAuditExport(ctx context.Context, args []string) error {
	if len(args) != 4 || os.Getenv("GOOGLE_CLOUD_PROJECT") == "" {
		return errors.New("purge-audit-export requires GOOGLE_CLOUD_PROJECT and channel scopeKind scopeID exportID")
	}
	db, err := firestoretx.NewClient(ctx, os.Getenv("GOOGLE_CLOUD_PROJECT"), os.Getenv("FIRESTORE_DATABASE_ID"))
	if err != nil {
		return err
	}
	purgeErr := audit.PurgeExport(ctx, db, args[0], args[1], args[2], args[3])
	return errors.Join(purgeErr, db.Close())
}
