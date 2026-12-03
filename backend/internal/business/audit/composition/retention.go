package composition

import (
	"context"
	"errors"
	"strings"

	"cloud.google.com/go/firestore"
	auditdb "github.com/963sup/line-mini-app-bot/internal/business/audit/internal/adapter/firestore"
)

// PurgeExport is a scoped maintenance entry point, independent of end-user sessions.
func PurgeExport(ctx context.Context, db *firestore.Client, channel, scopeKind, scopeID, exportID string) error {
	if scopeKind != "organization" && scopeKind != "enterprise" {
		return errors.New("invalid audit scope")
	}
	for _, part := range []string{channel, scopeID, exportID} {
		if part == "" || part == "." || part == ".." || strings.Contains(part, "/") {
			return errors.New("invalid audit export path")
		}
	}
	base := db.Collection("channels").Doc(channel).Collection(scopeKind + "s").Doc(scopeID)
	return auditdb.PurgeExport(ctx, db, base, exportID)
}
