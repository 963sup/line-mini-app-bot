// Package search implements cross-resource search over authorized candidates.
package search

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrInput       = errors.New("invalid explore query")
	ErrUnavailable = errors.New("explore source unavailable")
)

type Item struct {
	ID, DisplayName string
}

type Page struct {
	Items      []Item
	NextCursor string
}

// RepositorySource returns one ID-ordered page of active public repositories.
type RepositorySource interface {
	ListPublicRepositories(context.Context, string, string) (Page, error)
}

// Source searches a single category using the owning domain's current read policy.
type Source interface {
	SearchVisible(ctx context.Context, actor, text, position string) (Page, error)
}

type Service struct {
	Repositories RepositorySource
	Sources      map[string]Source
}

func supportedKind(kind string) bool {
	switch kind {
	case "repository", "issue", "discussion", "user", "topic", "wiki":
		return true
	default:
		return false
	}
}

func (s Service) Search(ctx context.Context, actor, kind, name, cursor string) (Page, error) {
	query := strings.ToLower(strings.TrimSpace(name))
	if actor == "" || !supportedKind(kind) || query == "" || utf8.RuneCountInString(name) > 128 || len(cursor) > 1024 {
		return Page{}, ErrInput
	}
	scopeBytes, _ := json.Marshal([]string{"explore-v1", actor, kind, query})
	scope := sha256.Sum256(scopeBytes)
	prefix := base64.RawURLEncoding.EncodeToString(scope[:]) + "."
	position := ""
	if cursor != "" {
		var valid bool
		position, valid = strings.CutPrefix(cursor, prefix)
		if !valid || position == "" {
			return Page{}, ErrInput
		}
	}
	page, err := s.searchPage(ctx, actor, kind, query, position)
	if err != nil {
		return Page{}, err
	}
	result := Page{Items: page.Items}
	if page.NextCursor != "" {
		result.NextCursor = prefix + page.NextCursor
	}
	return result, nil
}

func (s Service) searchPage(ctx context.Context, actor, kind, query, position string) (Page, error) {
	if source := s.Sources[kind]; source != nil {
		return source.SearchVisible(ctx, actor, query, position)
	}
	if kind != "repository" || s.Repositories == nil {
		return Page{}, ErrUnavailable
	}
	page, err := s.Repositories.ListPublicRepositories(ctx, actor, position)
	if err != nil {
		return Page{}, err
	}
	items := make([]Item, 0, len(page.Items))
	for _, item := range page.Items {
		if strings.Contains(strings.ToLower(item.DisplayName), query) {
			items = append(items, item)
		}
	}
	return Page{Items: items, NextCursor: page.NextCursor}, nil
}
