// Package label defines label selection and the results of label commands.
package label

import (
	"errors"
	"sort"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

var (
	ErrInput    = errors.New("invalid label input")
	ErrNotFound = errors.New("repository not found")
)

type Label struct {
	ID, RepositoryID, Name string
	CreatedAt              time.Time
}

// MaxAssignments bounds the labels on one classified resource.
const MaxAssignments = 10

// NormalizeIDs treats references as a bounded set and returns an independent slice.
func NormalizeIDs(ids []string) ([]string, error) {
	if len(ids) > MaxAssignments {
		return nil, ErrInput
	}
	result := append([]string{}, ids...)
	sort.Strings(result)
	for i, id := range result {
		if !repository.ValidResourceID(id) || (i > 0 && id == result[i-1]) {
			return nil, ErrInput
		}
	}
	return result, nil
}
