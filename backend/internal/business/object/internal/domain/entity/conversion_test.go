package entity

import "testing"

func TestUnmeasuredProgress(t *testing.T) {
	for _, c := range []Content{{Name: "draft"}, {Name: "work", Type: TypeWork}, {Name: "nonwork", Type: TypeNonWork, Quantity: "2"}} {
		if normalized, err := Normalize(c); err != nil || ProgressStatus(normalized) != "" {
			t.Fatalf("unmeasured %+v: %v", c, err)
		}
	}
	if _, err := Normalize(Content{Name: "invalid", Type: TypeWork, Quantity: "2", Unit: "m"}); err != ErrInput {
		t.Fatal("measured work missing completion", err)
	}
}
