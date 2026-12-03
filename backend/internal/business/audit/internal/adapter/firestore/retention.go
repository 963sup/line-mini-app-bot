package auditdb

import (
	"context"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/audit"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// PurgeExport enforces the scope's approved retention policy. Any hold document
// protects the export. A prior deletion receipt takes precedence after restore.
func PurgeExport(ctx context.Context, db *firestore.Client, base *firestore.DocumentRef, id string) error {
	return db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := base.Collection("auditExports").Doc(id)
		doc, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return nil
		}
		if err != nil {
			return err
		}
		marker := base.Collection("auditExportDeletions").Doc(id)
		_, err = tx.Get(marker)
		if err == nil {
			return tx.Delete(ref)
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		_, err = tx.Get(base.Collection("auditExportHolds").Doc(id))
		if err == nil {
			return nil
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		policyDoc, err := tx.Get(base.Collection("auditPolicies").Doc("export"))
		if status.Code(err) == codes.NotFound {
			return audit.ErrExportPolicy
		}
		if err != nil {
			return err
		}
		var p exportPolicy
		if err := policyDoc.DataTo(&p); err != nil {
			return err
		}
		var rec snapshot
		if err := doc.DataTo(&rec); err != nil {
			return err
		}
		if !p.approved() || rec.PolicyRevision <= 0 || rec.PolicyRevision > p.Revision || rec.DeleteAfter.IsZero() || rec.Watermark.IsZero() {
			return audit.ErrExportPolicy
		}
		// A revised approved policy may lengthen custody. Honor both the
		// original minimum and the current minimum from the original watermark.
		now := time.Now().UTC()
		if now.Before(rec.DeleteAfter) || now.Before(rec.Watermark.Add(time.Duration(p.RetentionSeconds)*time.Second)) {
			return nil
		}
		if err := tx.Create(marker, map[string]any{"deletedAt": firestore.ServerTimestamp, "policyRevision": p.Revision, "watermark": rec.Watermark}); err != nil {
			return err
		}
		return tx.Delete(ref)
	})
}
