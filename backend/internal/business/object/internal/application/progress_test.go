package application

import (
	"errors"
	"testing"

	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/entity"
)

func ptr(s string) *string { return &s }
func TestExactWorkStatus(t *testing.T) {
	for _, c := range []struct{ total, done, status string }{{"11", "0", objectentity.StatusNotStarted}, {"11", "5.5", objectentity.StatusInProgress}, {"11", "11.000000", objectentity.StatusCompleted}, {"999999999999999999.999999", "999999999999999999.999998", objectentity.StatusInProgress}, {"0.000001", "0.000001", objectentity.StatusCompleted}} {
		got, e := objectentity.WorkStatus(c.total, c.done)
		if e != nil || got != c.status {
			t.Fatal(c, got, e)
		}
	}
	for _, done := range []string{"-1", "12", "NaN", "Inf", "1e1", "1/2", "0.0000001", "1000000000000000000"} {
		if _, e := objectentity.WorkStatus("11", done); !errors.Is(e, objectentity.ErrInput) {
			t.Fatal(done, e)
		}
	}
}

func TestProgressConversionsAndAbsoluteUpdates(t *testing.T) {
	base := content()
	base.Quantity = "11"
	base.Type = "Engineering"
	current := objectentity.Object{Content: base, CreatorID: "A", Version: 3}
	update := objectentity.Update{Content: base, ExpectedVersion: 3}
	var got objectentity.Object
	var e error
	update.Type = " work "
	if _, e = objectentity.ApplyUpdate(current, "A", update); !errors.Is(e, objectentity.ErrInput) {
		t.Fatal("conversion silently defaulted", e)
	}
	update.CompletedQuantity = ptr("5.500000")
	got, e = objectentity.ApplyUpdate(current, "A", update)
	if e != nil || got.Status != objectentity.StatusInProgress || got.CompletedQuantity != "5.5" || got.Version != 4 {
		t.Fatal(got, e)
	}
	current = got
	update = objectentity.Update{Content: got.Content, ExpectedVersion: 4}
	got, e = objectentity.ApplyUpdate(current, "A", update)
	if e != nil || got.Version != 4 || got.CompletedQuantity != "5.5" {
		t.Fatal("reset/noop", got, e)
	}
	update.CompletedQuantity = ptr("")
	if _, e = objectentity.ApplyUpdate(current, "A", update); !errors.Is(e, objectentity.ErrInput) {
		t.Fatal("cleared work", e)
	}
	update.CompletedQuantity = nil
	update.Type = objectentity.TypeNonWork
	if _, e = objectentity.ApplyUpdate(current, "A", update); !errors.Is(e, objectentity.ErrProgressRemoval) {
		t.Fatal("lost actual work", e)
	}
	update.Type = objectentity.TypeWork
	update.Quantity = "2"
	if _, e = objectentity.ApplyUpdate(current, "A", update); !errors.Is(e, objectentity.ErrInput) {
		t.Fatal("shrank below done", e)
	}
	update.CompletedQuantity = ptr("2")
	got, e = objectentity.ApplyUpdate(current, "A", update)
	if e != nil || got.Status != objectentity.StatusCompleted || got.Quantity != "2" || got.CompletedQuantity != "2" {
		t.Fatal("batch adjustment", got, e)
	}
	update.ExpectedVersion = 2
	if _, e = objectentity.ApplyUpdate(current, "A", update); !errors.Is(e, objectentity.ErrConflict) {
		t.Fatal(e)
	}
	current.CompletedQuantity = "0"
	current.Status = objectentity.StatusNotStarted
	update = objectentity.Update{Content: current.Content, ExpectedVersion: current.Version}
	update.Type = objectentity.TypeNonWork
	got, e = objectentity.ApplyUpdate(current, "A", update)
	if e != nil || got.CompletedQuantity != "" || got.Status != "" {
		t.Fatal("zero conversion", got, e)
	}
	update = objectentity.Update{Content: got.Content, ExpectedVersion: got.Version}
	update.Type = objectentity.TypeWork
	if _, e = objectentity.ApplyUpdate(got, "A", update); !errors.Is(e, objectentity.ErrInput) {
		t.Fatal("nonwork conversion reset", e)
	}
}
