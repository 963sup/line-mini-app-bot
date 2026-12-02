package entity

import (
	"errors"
	"reflect"
	"testing"

	"github.com/963sup/line-mini-app-bot/internal/business/journal"
)

func TestApplyReferenceCheck(t *testing.T) {
	work := journal.Work{Name: "task", Percent: 45, Reference: &journal.Reference{Kind: "repository", ID: "r"}, ObjectID: "o", SpaceIDs: []string{"p"}, ObjectName: "object", SpaceNames: []string{"space"}}
	got := work

	if err := ApplyReferenceCheck(&got, journal.ErrNotFound, false); err != journal.ErrNotFound || !reflect.DeepEqual(got, work) {
		t.Fatal("write should reject an inaccessible reference without redacting it")
	}
	unavailable := errors.New("storage unavailable")
	if err := ApplyReferenceCheck(&got, unavailable, true); err != unavailable {
		t.Fatal("read should propagate a lookup failure")
	}
	if err := ApplyReferenceCheck(&got, journal.ErrNotFound, true); err != nil {
		t.Fatal(err)
	}
	want := journal.Work{Name: work.Name, Percent: work.Percent}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("redaction should retain only the journaled work")
	}
}
