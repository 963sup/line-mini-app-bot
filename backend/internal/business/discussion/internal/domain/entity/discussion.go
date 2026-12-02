package entity

import (
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	"github.com/963sup/line-mini-app-bot/internal/business/label"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	ErrInput            = discussion.ErrInput
	ErrNotFound         = discussion.ErrNotFound
	ErrForbidden        = discussion.ErrForbidden
	ErrConflict         = discussion.ErrConflict
	ErrCreationConflict = discussion.ErrCreationConflict
)

func Normalize(c discussion.Content) (discussion.Content, error) {
	c.Title, c.Body = strings.TrimSpace(c.Title), strings.TrimSpace(c.Body)
	if !utf8.ValidString(c.Title) || !utf8.ValidString(c.Body) || c.Title == "" || utf8.RuneCountInString(c.Title) > 120 || utf8.RuneCountInString(c.Body) > 8000 {
		return discussion.Content{}, ErrInput
	}
	return c, nil
}

func NormalizeComment(body string) (string, error) {
	body = strings.TrimSpace(body)
	if !utf8.ValidString(body) || body == "" || utf8.RuneCountInString(body) > 4000 {
		return "", ErrInput
	}
	return body, nil
}

func ApplyUpdate(current discussion.Discussion, actor string, input discussion.Update) (discussion.Discussion, error) {
	if actor == "" || (!current.CanEdit(actor) && (input.Title != current.Title || input.Body != current.Body || input.LabelIDs == nil)) {
		return discussion.Discussion{}, ErrForbidden
	}
	c, err := Normalize(input.Content)
	if err != nil || input.ExpectedVersion < 1 {
		return discussion.Discussion{}, ErrInput
	}
	if current.Version != input.ExpectedVersion {
		return discussion.Discussion{}, ErrConflict
	}
	ids := current.LabelIDs
	if input.LabelIDs != nil {
		ids, err = label.NormalizeIDs(*input.LabelIDs)
		if err != nil {
			return discussion.Discussion{}, ErrInput
		}
	}
	if c.Title == current.Title && c.Body == current.Body && slices.Equal(current.LabelIDs, ids) {
		return current, nil
	}
	if current.Version >= repository.MaxResourceNumber {
		return discussion.Discussion{}, ErrConflict
	}
	current.Title, current.Body = c.Title, c.Body
	current.LabelIDs = append([]string{}, ids...)
	current.Version++
	return current, nil
}

func ApplyCommentUpdate(current discussion.Comment, actor, body string, version int64) (discussion.Comment, error) {
	if !current.CanEdit(actor) {
		return discussion.Comment{}, ErrForbidden
	}
	body, err := NormalizeComment(body)
	if err != nil || version < 1 {
		return discussion.Comment{}, ErrInput
	}
	if current.Version != version {
		return discussion.Comment{}, ErrConflict
	}
	if body == current.Body {
		return current, nil
	}
	if current.Version >= repository.MaxResourceNumber {
		return discussion.Comment{}, ErrConflict
	}
	current.Body = body
	current.Version++
	return current, nil
}
