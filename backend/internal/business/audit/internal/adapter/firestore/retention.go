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
		deletion, err := tx.Get(marker)
		if err == nil {
			var receipt struct {
				DeletedAt      time.Time `firestore:"deletedAt"`
				PolicyRevision int64     `firestore:"policyRevision"`
				Watermark      time.Time `firestore:"watermark"`
			}
			var restored snapshot
			if err := deletion.DataTo(&receipt); err != nil {
				return err
			}
			if err := doc.DataTo(&restored); err != nil {
				return err
			}
			if restored.PolicyRevision <= 0 || receipt.PolicyRevision < restored.PolicyRevision || receipt.Watermark.IsZero() || !receipt.Watermark.Equal(restored.Watermark) || receipt.DeletedAt.Before(receipt.Watermark) {
				return audit.ErrExportPolicy
			}
			return tx.Delete(ref)
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		hold, err := tx.Get(base.Collection("auditExportHolds").Doc(id))
		if err == nil {
			var terms struct {
				ApprovedBy       string `firestore:"approvedBy"`
				Basis            string `firestore:"basis"`
				ReleaseCondition string `firestore:"releaseCondition"`
			}
			if err := hold.DataTo(&terms); err != nil {
				return err
			}
			if terms.ApprovedBy == "" || terms.Basis == "" || terms.ReleaseCondition == "" {
				return audit.ErrExportPolicy
			}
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
