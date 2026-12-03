package entity

import (
	"testing"
	"time"
)

func TestRepositoryDeletionWindow(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 30, 0, 0, time.UTC)
	for _, state := range []string{"ACTIVE", "ARCHIVED"} {
		r := Repository{ID: "stable", OwnerID: "owner", Slug: "engineering", Status: state, Visibility: Public, Version: 8}
		if _, err := r.Delete(8, "somewhere/engineering", now); err != ErrInput {
			t.Fatalf("confirmation: %v", err)
		}
		if _, err := r.Delete(7, "owner/engineering", now); err != ErrConflict {
			t.Fatalf("stale delete: %v", err)
		}
		d, err := r.Delete(8, "owner/engineering", now)
		if err != nil || d.ReadableState() || d.Visibility != Private || d.Version != 9 || d.RestoreUntil.Sub(now) != 90*24*time.Hour {
			t.Fatalf("deletion: %+v %v", d, err)
		}
		for _, blocked := range []time.Time{now.Add(-time.Nanosecond), d.RestoreUntil, d.RestoreUntil.Add(time.Nanosecond)} {
			if _, err := d.Restore(9, "engineering", blocked); err != ErrConflict {
				t.Fatalf("boundary %v: %v", blocked, err)
			}
		}
		restored, err := d.Restore(9, "replacement", d.RestoreUntil.Add(-time.Nanosecond))
		if err != nil || restored.ID != r.ID || restored.OwnerID != r.OwnerID || restored.Status != r.Status || restored.Slug != "replacement" || restored.Version != 10 || restored.Visibility != Private || !restored.RestoreUntil.IsZero() {
			t.Fatalf("restore: %+v %v", restored, err)
		}
	}
}
