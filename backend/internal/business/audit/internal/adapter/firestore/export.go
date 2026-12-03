package auditdb

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/audit"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type exportPolicy struct {
	Revision         int64    `firestore:"revision"`
	ApprovedBy       string   `firestore:"approvedBy"`
	LegalBasis       string   `firestore:"legalBasis"`
	DataClass        string   `firestore:"dataClass"`
	Exporters        []string `firestore:"exporters"`
	DownloadSeconds  int64    `firestore:"downloadSeconds"`
	RetentionSeconds int64    `firestore:"retentionSeconds"`
}

func (p exportPolicy) approved() bool {
	return p.Revision > 0 && p.ApprovedBy != "" && p.LegalBasis != "" && p.DataClass == "governance-audit" && p.DownloadSeconds > 0 && p.RetentionSeconds >= p.DownloadSeconds && p.RetentionSeconds <= int64((time.Duration(1<<63-1))/time.Second)
}

type snapshot struct {
	Actor          string       `firestore:"actor"`
	Filter         audit.Filter `firestore:"filter"`
	PolicyRevision int64        `firestore:"policyRevision"`
	Watermark      time.Time    `firestore:"watermark"`
	ExpiresAt      time.Time    `firestore:"expiresAt"`
	DeleteAfter    time.Time    `firestore:"deleteAfter"`
	Count          int          `firestore:"count"`
	Payload        []byte       `firestore:"payload"`
}

// Archive the approved projection under Firestore encryption at rest. Download
// requires the same projection to remain visible through the source domains.
func (s Store) Export(ctx context.Context, actor string, scope audit.Scope, id string, filter *audit.Filter) (*audit.ExportResult, error) {
	if actor == "" || scope.ID == "" || strings.Contains(scope.ID, "/") || (scope.Kind != "organization" && scope.Kind != "enterprise") || s.Authorize == nil {
		return nil, audit.ErrNotFound
	}
	if len(id) != 36 || strings.Contains(id, "/") {
		return nil, audit.ErrQuery
	}
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, audit.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*audit.ExportResult, error) {
		if err := s.checkOwner(tx, root, scope, actor); err != nil {
			return nil, err
		}
		base := root.Collection(scope.Kind + "s").Doc(scope.ID)
		policyDoc, err := tx.Get(base.Collection("auditPolicies").Doc("export"))
		if status.Code(err) == codes.NotFound {
			return nil, audit.ErrExportPolicy
		}
		if err != nil {
			return nil, err
		}
		var p exportPolicy
		if err = policyDoc.DataTo(&p); err != nil {
			return nil, err
		}
		if !p.approved() {
			return nil, audit.ErrExportPolicy
		}
		if !slices.Contains(p.Exporters, actor) {
			return nil, audit.ErrNotFound
		}
		_, err = tx.Get(base.Collection("auditExportDeletions").Doc(id))
		if err == nil {
			return nil, audit.ErrNotFound
		}
		if status.Code(err) != codes.NotFound {
			return nil, err
		}
		ref := base.Collection("auditExports").Doc(id)
		doc, err := tx.Get(ref)
		exists := err == nil
		if !exists && status.Code(err) != codes.NotFound {
			return nil, err
		}
		now := time.Now().UTC()
		var rec snapshot
		if exists {
			if err := doc.DataTo(&rec); err != nil {
				return nil, err
			}
			if rec.Actor != actor || rec.PolicyRevision != p.Revision || !now.Before(rec.ExpiresAt) {
				return nil, audit.ErrNotFound
			}
		} else if filter == nil {
			return nil, audit.ErrNotFound
		}
		if filter != nil {
			f := *filter
			f.Limit = 100
			f.From = f.From.UTC().Truncate(time.Microsecond)
			f.Until = f.Until.UTC().Truncate(time.Microsecond)
			if !f.From.Before(f.Until) || f.From.Before(now.Add(-audit.OnlineWindow)) || f.Until.After(now) || len(f.Action) > 128 || len(f.RequestID) > 128 {
				return nil, audit.ErrQuery
			}
			if exists && (!f.From.Equal(rec.Filter.From) || !f.Until.Equal(rec.Filter.Until) || f.Action != rec.Filter.Action || f.RequestID != rec.Filter.RequestID) {
				return nil, audit.ErrExportConflict
			}
			if !exists {
				rec = snapshot{Actor: actor, Filter: f, PolicyRevision: p.Revision, Watermark: now.Truncate(time.Microsecond), ExpiresAt: now.Add(time.Duration(p.DownloadSeconds) * time.Second).Truncate(time.Microsecond), DeleteAfter: now.Add(time.Duration(p.RetentionSeconds) * time.Second).Truncate(time.Microsecond)}
			}
		}
		page, err := s.projectPage(tx, root, scope, rec.Filter, nil, now)
		if err != nil {
			return nil, err
		}
		if page.Next != nil {
			return nil, audit.ErrExportConflict
		}
		raw, err := json.Marshal(page.Events)
		if err != nil {
			return nil, err
		}
		if len(raw) > 768*1024 {
			return nil, audit.ErrExportConflict
		}
		if exists {
			if !bytes.Equal(raw, rec.Payload) {
				return nil, audit.ErrNotFound
			}
		} else {
			rec.Payload = raw
			rec.Count = len(page.Events)
			if err := tx.Create(ref, rec); err != nil {
				return nil, err
			}
		}
		return &audit.ExportResult{Export: audit.Export{ID: id, Watermark: rec.Watermark, ExpiresAt: rec.ExpiresAt, Count: rec.Count}, Events: page.Events}, nil
	})
}
