package application

import (
	"errors"
	"strings"
	"testing"

	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/entity"
)

func TestSpaceBindingOptionalAndUpdates(t *testing.T) {
	c := content()
	c.SpaceID = "C" + strings.Repeat("a", 32)
	if _, err := objectentity.Normalize(c); !errors.Is(err, objectentity.ErrInput) {
		t.Fatalf("LINE group accepted as business space: %v", err)
	}
	c.SpaceID = strings.Repeat("a", 32)
	current := objectentity.Object{Content: c, CreatorID: "A", Status: objectentity.StatusNotStarted, Version: 1}
	u := objectentity.Update{Content: content(), ExpectedVersion: 1}
	got, err := objectentity.ApplyUpdate(current, "A", u)
	if err != nil || got.SpaceID != c.SpaceID {
		t.Fatalf("omission lost binding: %+v %v", got, err)
	}
	empty := ""
	u.SpaceID = &empty
	got, err = objectentity.ApplyUpdate(current, "A", u)
	if err != nil || got.SpaceID != "" || got.Version != 2 {
		t.Fatalf("explicit clear: %+v %v", got, err)
	}
	next := strings.Repeat("b", 32)
	u.SpaceID = &next
	got, err = objectentity.ApplyUpdate(current, "A", u)
	if err != nil || got.SpaceID != next {
		t.Fatalf("explicit assignment: %+v %v", got, err)
	}
}
