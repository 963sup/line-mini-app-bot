// Package audit projects governance facts that source domains have authorized
// for the requesting owner in the current transaction.
package audit

import (
	"errors"
	"slices"
	"strings"
	"time"
)

const OnlineWindow = 180 * 24 * time.Hour

var ErrQuery = errors.New("invalid audit query")
var ErrNotFound = errors.New("audit scope not found")

type Scope struct{ Kind, ID string }

// Event contains only fields approved for the management log. ID must be
// an opaque, stable fact identifier, never an invitation or receipt secret.
type Event struct {
	ID                   string
	Actor                string
	Action               string
	Resource             string
	Result               string
	ScopeType            string
	ScopeID              string
	RequestID            string
	PreviousRole         string
	Role                 string
	PreviousEnterpriseID string
	EnterpriseID         string
	PreviousStatus       string
	Status               string
	PreviousVisibility   string
	Visibility           string
	Revision             int64
	At                   time.Time
}

type Filter struct {
	Action, RequestID string
	From, Until       time.Time
	Limit             int
}

type Position struct {
	At time.Time
	ID string
}

type Page struct {
	Events []Event
	Next   *Position
}

// ProjectPage merges authorized source facts in descending time and ID order.
// Sources must supply the candidate window from the same authorized snapshot.
// Until is exclusive. The 180-day boundary is recomputed on every request.
func ProjectPage(now time.Time, filter Filter, after *Position, candidates []Event) (Page, error) {
	if now.IsZero() || filter.Limit < 1 || filter.Limit > 100 ||
		(!filter.From.IsZero() && !filter.Until.IsZero() && !filter.From.Before(filter.Until)) ||
		(after != nil && (after.ID == "" || after.At.IsZero())) {
		return Page{}, ErrQuery
	}
	cutoff := now.UTC().Add(-OnlineWindow)
	items := make([]Event, 0)
	for _, e := range candidates {
		if e.ID == "" || e.Action == "" || e.At.After(now) || !e.At.After(cutoff) || e.At.Before(filter.From) ||
			(!filter.Until.IsZero() && !e.At.Before(filter.Until)) ||
			(filter.Action != "" && e.Action != filter.Action) || (filter.RequestID != "" && e.RequestID != filter.RequestID) {
			continue
		}
		if after != nil && (e.At.After(after.At) || (e.At.Equal(after.At) && e.ID >= after.ID)) {
			continue
		}
		items = append(items, e)
	}
	slices.SortFunc(items, func(a, b Event) int {
		if c := b.At.Compare(a.At); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	items = slices.CompactFunc(items, func(a, b Event) bool { return a.ID == b.ID && a.At.Equal(b.At) })
	page := Page{Events: items}
	if len(items) > filter.Limit {
		page.Events = items[:filter.Limit]
		last := page.Events[filter.Limit-1]
		page.Next = &Position{At: last.At, ID: last.ID}
	}
	return page, nil
}
