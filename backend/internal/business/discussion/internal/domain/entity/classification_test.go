package entity

import (
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	"strings"
	"testing"
)

func TestMemberClassificationCannotEditContent(t *testing.T) {
	current := discussion.Discussion{AuthorID: "author", Title: "Original", Version: 1}
	ids := []string{strings.Repeat("a", 32)}
	change := discussion.Update{Content: discussion.Content{Title: current.Title}, LabelIDs: &ids, ExpectedVersion: 1}
	result, err := ApplyUpdate(current, "member", change)
	if err != nil || len(result.LabelIDs) != 1 || result.Version != 2 {
		t.Fatalf("member classification: %+v %v", result, err)
	}
	change.Body = "unauthorized edit"
	if _, err := ApplyUpdate(current, "member", change); !errors.Is(err, ErrForbidden) {
		t.Fatalf("mixed edit: %v", err)
	}
}
