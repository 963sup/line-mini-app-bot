// Package change compares the fields released by a source for two retained revisions.
package change

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"
)

var ErrNotFound = errors.New("resource history unavailable")

type Version struct {
	At       time.Time
	AuthorID string
	Fields   map[string]string
}

type Field struct{ Field, Before, After string }
type Diff struct {
	Fields               []Field
	FromAt, ToAt         time.Time
	FromAuthor, ToAuthor *identity.Attribution
}

func Compare(from, to Version) Diff {
	out := Diff{FromAt: from.At, ToAt: to.At, Fields: []Field{}}
	for key, before := range from.Fields {
		if after, ok := to.Fields[key]; ok && before != after {
			out.Fields = append(out.Fields, Field{key, before, after})
		}
	}
	slices.SortFunc(out.Fields, func(a, b Field) int {
		return cmp.Compare(a.Field, b.Field)
	})
	return out
}
