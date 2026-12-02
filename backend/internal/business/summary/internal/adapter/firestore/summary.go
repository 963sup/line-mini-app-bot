package firestore

import (
	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
	"github.com/963sup/line-mini-app-bot/internal/business/summary/internal/domain/entity/messagecollection"
	summaryentity "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/domain/entity/summarization"
)

import (
	"context"
	"errors"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Summary struct {
	Client    *firestore.Client
	ChannelID string
}
type chatState struct {
	Disabled                     bool
	Epoch, Revision, LastControl int64
}

// Edit only updates a retained original, preserving its original expiry and
// rejecting reordered edits. A revision change triggers source revalidation
// before delivery of a cached result.
func (s *Summary) editOperation(ctx context.Context, g, id, text string, timestamp int64) error {
	if id == "" || timestamp <= 0 || timestamp > time.Now().Add(time.Minute).UnixMilli() {
		return nil
	}
	root := s.group(g)
	ref := root.Collection("summaryMessages").Doc(firestorekey.Encode(id))
	return s.Client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		st, err := state(tx, root)
		if err != nil {
			return err
		}
		doc, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return nil
		}
		if err != nil {
			return err
		}
		var m summarycontract.Message
		if err := decodeMessage(doc, &m); err != nil {
			return err
		}
		if !messagecollection.ApplyEdit(&m, text, timestamp, st.Epoch, time.Now()) {
			return nil
		}
		st.Revision++
		if err := tx.Set(root, st); err != nil {
			return err
		}
		return tx.Set(ref, messageDocument(m))
	})
}

func (s *Summary) group(g string) *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("summaryGroups").Doc(firestorekey.Encode(g))
}

func state(tx *firestore.Transaction, r *firestore.DocumentRef) (chatState, error) {
	st, err := existingState(tx, r)
	if status.Code(err) == codes.NotFound {
		return st, nil
	}
	return st, err
}

func (s *Summary) collectOperation(ctx context.Context, g string, m summarycontract.Message) error {
	now := time.Now()
	if !messagecollection.CanCollect(m, now) {
		return nil
	}
	root := s.group(g)
	ref := root.Collection("summaryMessages").Doc(firestorekey.Encode(m.ID))
	return s.Client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		st, e := state(tx, root)
		if e != nil {
			return e
		}

		_, e = tx.Get(ref)
		if e == nil {
			return nil
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		if m.OccurredAt.UnixMilli() < st.LastControl {
			return nil
		}
		messagecollection.Retain(&m, st.Epoch)
		return tx.Create(ref, messageDocument(m))
	})
}

func (s *Summary) unsendOperation(ctx context.Context, g, id string) error {
	if id == "" {
		return nil
	}
	root := s.group(g)
	err := s.Client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		st, e := state(tx, root)
		if e != nil {
			return e
		}
		ref := root.Collection("summaryMessages").Doc(firestorekey.Encode(id))
		doc, err := tx.Get(ref)
		if err == nil {
			var msg messageDocument
			if err := doc.DataTo(&msg); err != nil {
				return err
			}
			if msg.Deleted {
				return nil
			}
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		st.Revision++
		if e := tx.Set(root, st); e != nil {
			return e
		}
		// A tombstone prevents a delayed original message from restoring content.
		return tx.Set(ref, messageDocument{ID: id, Deleted: true, Epoch: st.Epoch, ExpireAt: time.Now().Add(48 * time.Hour)})
	})
	if err != nil {
		return err
	}
	// Saving a result checks the tombstone in its own transaction.
	query := root.Collection("summaryJobs").Where("Sources", "array-contains", id).Limit(100)
	return s.cleanPages(ctx, query, nil, func(tx *firestore.Transaction, ref *firestore.DocumentRef) error {
		return tx.Update(ref, []firestore.Update{
			{Path: "Result", Value: ""},
			{Path: "Sources", Value: []string{}},
			{Path: "SourceEdits", Value: []int64{}},
			{Path: "Status", Value: "done"},
		})
	})
}

func (s *Summary) createOrGetJobOperation(ctx context.Context, g, event, command string, timestamp int64) (summaryentity.Job, error) {
	root := s.group(g)
	id := firestorekey.Encode(event)
	ref := root.Collection("summaryJobs").Doc(id)
	var job summaryentity.Job
	now := time.Now().UTC()
	retry := uuid.NewString()
	err := s.Client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		old, e := tx.Get(ref)
		if e == nil {
			return decodeJob(old, &job)
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		st, e := state(tx, root)
		if e != nil {
			return e
		}
		job = summaryentity.Job{ID: id, GroupID: g, Kind: "summary", Status: "pending", Cutoff: now, ExpireAt: now.Add(24 * time.Hour), RetryKey: retry}
		job.Epoch, job.Revision = st.Epoch, st.Revision
		if e := tx.Set(root, st); e != nil {
			return e
		}
		return tx.Create(ref, jobDocument(job))
	})
	return job, err
}

func (s *Summary) claimOperation(ctx context.Context, g, id string) (summaryentity.Job, bool, error) {
	var j summaryentity.Job
	claimed := false
	root := s.group(g)
	ref := root.Collection("summaryJobs").Doc(id)
	lease := uuid.NewString()
	err := s.Client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		claimed = false
		d, e := tx.Get(ref)
		if status.Code(e) == codes.NotFound {
			return nil
		}
		if e != nil {
			return e
		}
		if e = decodeJob(d, &j); e != nil {
			return e
		}
		if j.Status != "pending" || (j.Kind != "summary" && j.Kind != "purge") {
			return nil
		}
		now := time.Now()
		if !j.ExpireAt.After(now) {
			return tx.Update(ref, []firestore.Update{{Path: "Status", Value: "expired"}, {Path: "Result", Value: ""}})
		}
		if j.LeaseUntil.After(now) {
			return errors.New("summary job busy")
		}
		j.Lease = lease
		j.LeaseUntil = now.Add(2 * time.Minute)
		claimed = true
		return tx.Set(ref, jobDocument(j))
	})
	return j, claimed, err
}

func (s *Summary) messagesOperation(ctx context.Context, j summaryentity.Job) ([]summarycontract.Message, error) {
	root := s.group(j.GroupID)
	var result []summarycontract.Message
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		job, err := transactionJob(tx, root.Collection("summaryJobs").Doc(j.ID))
		if err != nil {
			return err
		}
		st, err := existingState(tx, root)
		if err != nil {
			return err
		}
		now := time.Now()
		if !holdsLease(job, j.Lease, now) || !publishable(job, st, now) {
			return errors.New("summary source read no longer authorized")
		}
		query := root.Collection("summaryMessages").Where("OccurredAt", ">=", job.Cutoff.Add(-24*time.Hour)).Where("OccurredAt", "<=", job.Cutoff).OrderBy("OccurredAt", firestore.Desc).Limit(100)
		docs, err := tx.Documents(query).GetAll()
		if err != nil {
			return err
		}
		result = make([]summarycontract.Message, 0, len(docs))
		for i := len(docs) - 1; i >= 0; i-- {
			var m summarycontract.Message
			if err := decodeMessage(docs[i], &m); err != nil {
				return err
			}
			if m.Epoch == job.Epoch && !m.Deleted && m.ExpireAt.After(now) {
				result = append(result, m)
			}
		}
		return nil
	}, firestore.ReadOnly)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func existingState(tx *firestore.Transaction, root *firestore.DocumentRef) (chatState, error) {
	var st chatState
	doc, err := tx.Get(root)
	if err == nil {
		err = doc.DataTo(&st)
	}
	return st, err
}

// Read the exact source versions inside the same snapshot as the job.
func sourcesCurrent(tx *firestore.Transaction, root *firestore.DocumentRef, j summaryentity.Job, now time.Time) (bool, error) {
	if j.SourceEdits == nil || len(j.SourceEdits) != len(j.Sources) {
		return false, nil
	}
	if len(j.Sources) == 0 {
		return true, nil
	}
	refs := make([]*firestore.DocumentRef, len(j.Sources))
	for i, id := range j.Sources {
		refs[i] = root.Collection("summaryMessages").Doc(firestorekey.Encode(id))
	}
	docs, err := tx.GetAll(refs)
	if err != nil {
		return false, err
	}
	for i, doc := range docs {
		if !doc.Exists() {
			return false, nil
		}
		var m summarycontract.Message
		if err := decodeMessage(doc, &m); err != nil {
			return false, err
		}
		if m.ID != j.Sources[i] || m.Epoch != j.Epoch || m.Deleted || m.EditedAt != j.SourceEdits[i] || !m.ExpireAt.After(now) {
			return false, nil
		}
	}
	return true, nil
}

func (s *Summary) saveResultOperation(ctx context.Context, j summaryentity.Job) error {
	root := s.group(j.GroupID)
	ref := root.Collection("summaryJobs").Doc(j.ID)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		st, err := existingState(tx, root)
		if err != nil {
			return err
		}
		stored, err := transactionJob(tx, ref)
		if err != nil {
			return err
		}
		if stored.Status != "pending" {
			return nil
		}
		now := time.Now()
		if !holdsLease(stored, j.Lease, now) {
			return errors.New("summary lease changed")
		}
		if !publishable(stored, st, now) || !j.ExpireAt.After(now) {
			return nil
		}
		ok, err := sourcesCurrent(tx, root, j, now)
		if err != nil || !ok {
			return err
		}
		stored.Result, stored.Sources, stored.SourceEdits = j.Result, j.Sources, j.SourceEdits
		stored.Revision, stored.ExpireAt = st.Revision, j.ExpireAt
		return tx.Set(ref, jobDocument(stored))
	})
}

func transactionJob(tx *firestore.Transaction, ref *firestore.DocumentRef) (summaryentity.Job, error) {
	var job summaryentity.Job
	snap, err := tx.Get(ref)
	if err != nil {
		return job, err
	}
	err = decodeJob(snap, &job)
	return job, err
}

func publishable(j summaryentity.Job, st chatState, now time.Time) bool {
	return j.Kind == "summary" && j.Status == "pending" && j.Epoch == st.Epoch && j.ExpireAt.After(now)
}

func holdsLease(stored summaryentity.Job, lease string, now time.Time) bool {
	return stored.Status == "pending" && lease != "" && stored.Lease == lease && stored.LeaseUntil.After(now)
}

func (s *Summary) markDoneOperation(ctx context.Context, j summaryentity.Job) error {
	ref := s.group(j.GroupID).Collection("summaryJobs").Doc(j.ID)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		stored, err := transactionJob(tx, ref)
		if err != nil {
			return err
		}
		if stored.Status != "pending" {
			return nil
		}
		if !holdsLease(stored, j.Lease, time.Now()) {
			return errors.New("summary lease changed")
		}
		return tx.Update(ref, []firestore.Update{{Path: "Status", Value: "done"}, {Path: "Result", Value: ""}, {Path: "LeaseUntil", Value: time.Time{}}})
	})
}

func (s *Summary) canPublishOperation(ctx context.Context, j summaryentity.Job) (bool, error) {
	root := s.group(j.GroupID)
	ref := root.Collection("summaryJobs").Doc(j.ID)
	var current bool
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current = false
		st, err := existingState(tx, root)
		if err != nil {
			return err
		}
		stored, err := transactionJob(tx, ref)
		if err != nil {
			return err
		}
		if stored.Status != "pending" {
			return nil
		}
		now := time.Now()
		if !holdsLease(stored, j.Lease, now) {
			return errors.New("summary lease not held")
		}
		if !publishable(stored, st, now) || stored.Result != j.Result {
			return nil
		}
		// Unstarted jobs have no sources yet. The revision is a fast path for
		// verified results and a conservative fence for legacy cached results.
		if stored.Result == "" || stored.Revision == st.Revision {
			current = true
			return nil
		}
		current, err = sourcesCurrent(tx, root, stored, now)
		return err
	}, firestore.ReadOnly)
	return current, err
}

func (s *Summary) purgePriorEpochsOperation(ctx context.Context, j summaryentity.Job) error {
	root := s.group(j.GroupID)
	if j.ID == "" || j.Lease == "" {
		return errors.New("missing purge authority")
	}
	authorize := func(tx *firestore.Transaction) error {
		stored, err := transactionJob(tx, root.Collection("summaryJobs").Doc(j.ID))
		if err != nil {
			return err
		}
		st, err := existingState(tx, root)
		if err != nil {
			return err
		}
		now := time.Now()
		if stored.Epoch > st.Epoch || stored.Kind != "purge" || stored.Epoch != j.Epoch || !holdsLease(stored, j.Lease, now) || !stored.ExpireAt.After(now) {
			return errors.New("purge job no longer authorized")
		}
		return nil
	}
	for _, collection := range []string{"summaryMessages", "summaryJobs"} {
		query := root.Collection(collection).Where("Epoch", "<", j.Epoch).Limit(200)
		if err := s.cleanPages(ctx, query, authorize, func(tx *firestore.Transaction, ref *firestore.DocumentRef) error {
			return tx.Delete(ref)
		}); err != nil {
			return err
		}
	}
	return nil
}

// cleanPages retries selection and mutation together when a matching document changes.
func (s *Summary) cleanPages(ctx context.Context, query firestore.Query, authorize func(*firestore.Transaction) error, apply func(*firestore.Transaction, *firestore.DocumentRef) error) error {
	for {
		var empty bool
		err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			if authorize != nil {
				if err := authorize(tx); err != nil {
					return err
				}
			}
			docs, err := tx.Documents(query).GetAll()
			if err != nil {
				return err
			}
			empty = len(docs) == 0
			for _, doc := range docs {
				if err := apply(tx, doc.Ref); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || empty {
			return err
		}
	}
}
