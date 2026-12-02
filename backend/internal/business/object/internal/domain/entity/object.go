package entity

import (
	"github.com/963sup/line-mini-app-bot/internal/business/object"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/policy"
	"github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/valueobject"
)

var ErrProgressRemoval = object.ErrProgressRemoval

var ErrInput = object.ErrInput

var ErrNotFound = object.ErrNotFound

var ErrForbidden = object.ErrForbidden

var ErrConflict = object.ErrConflict

var ErrCreationConflict = object.ErrCreationConflict

var ErrUnavailable = object.ErrUnavailable

const maxObjectVersion int64 = 1<<53 - 1 // Largest exact integer in the public JSON contract.

var resourceID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ValidID checks the document key used for objects and their templates.
func ValidID(id string) bool { return resourceID.MatchString(id) }

type Content = object.Content
type ReferenceSnapshot = object.ReferenceSnapshot
type Object = object.Object
type SourceUpdate = object.SourceUpdate
type Update = object.Update

// New validates the prepared content for a manual object or a template node.
// Creation defaults are applied before persistence so legacy inputs retain absent completion.
func New(id, repositoryID, creatorID string, content Content, at time.Time) (Object, error) {
	content, err := Normalize(content)
	if err != nil {
		return Object{}, err
	}
	return Object{
		Content: content, ID: id, RepositoryID: repositoryID, CreatorID: creatorID,
		Status: InitialStatus(content), Version: 1, CreatedAt: at, UpdatedAt: at,
	}, nil
}

func CanEdit(v Object, actor string) bool { return policy.CanEdit(actor, v.CreatorID) }

const TypeWork = object.TypeWork

const TypeNonWork = object.TypeNonWork

const StatusNotStarted = object.StatusNotStarted

const StatusInProgress = object.StatusInProgress

const StatusCompleted = object.StatusCompleted

func ValidStatus(s string) bool {
	switch s {
	case StatusNotStarted, StatusInProgress, StatusCompleted:
		return true
	default:
		return false
	}
}

// WorkStatus compares exact decimal quantities.
func WorkStatus(total, done string) (string, error) {
	quantity, ok := valueobject.ParseQuantity(total)
	completed, valid := valueobject.ParseQuantity(done)
	if !ok || !valid || quantity.IsZero() || completed.Compare(quantity) > 0 {
		return "", ErrInput
	}
	switch {
	case completed.IsZero():
		return StatusNotStarted, nil
	case completed.Compare(quantity) == 0:
		return StatusCompleted, nil
	default:
		return StatusInProgress, nil
	}
}

// NormalizeCreation supplies the initial completed quantity for new tracked work.
func NormalizeCreation(c Content) (Content, error) {
	if strings.TrimSpace(c.Type) == TypeWork && strings.TrimSpace(c.Quantity) != "" && c.CompletedQuantity == "" {
		c.CompletedQuantity = "0"
	}
	return Normalize(c)
}

// InitialStatus derives the initial state of normalized creation content.
func InitialStatus(c Content) string {
	if c.Type == TypeWork && c.CompletedQuantity != "" {
		status, _ := WorkStatus(c.Quantity, c.CompletedQuantity)
		return status
	}
	return StatusNotStarted
}

func Normalize(c Content) (Content, error) {
	if c.ParentID != "" && !ValidID(c.ParentID) {
		return Content{}, ErrInput
	}
	c.SpaceID = strings.TrimSpace(c.SpaceID)
	if c.SpaceID != "" && !resourceID.MatchString(c.SpaceID) {
		return Content{}, ErrInput
	}
	fields := []struct {
		v        *string
		limit    int
		required bool
	}{{&c.Name, 120, true}, {&c.Description, 8000, false}, {&c.Type, 80, false}, {&c.Unit, 32, false}, {&c.SourceDocument, 200, false}, {&c.SourceRevision, 80, false}, {&c.SourceItemNo, 80, false}, {&c.SourcePages, 80, false}, {&c.MaterialCode, 120, false}}
	for _, f := range fields {
		*f.v = strings.TrimSpace(*f.v)
		if !utf8.ValidString(*f.v) || utf8.RuneCountInString(*f.v) > f.limit || (f.required && *f.v == "") {
			return Content{}, ErrInput
		}
	}
	c.Quantity = strings.TrimSpace(c.Quantity)
	if c.Quantity != "" {
		q, ok := valueobject.ParseQuantity(c.Quantity)
		if !ok || q.IsZero() {
			return Content{}, ErrInput
		}
		c.Quantity = q.String()
	}
	if c.CompletedQuantity != "" {
		c.CompletedQuantity = strings.TrimSpace(c.CompletedQuantity)
		if c.Type != TypeWork || c.Unit == "" {
			return Content{}, ErrInput
		}
		if _, e := WorkStatus(c.Quantity, c.CompletedQuantity); e != nil {
			return Content{}, e
		}
		done, _ := valueobject.ParseQuantity(c.CompletedQuantity)
		c.CompletedQuantity = done.String()
	}
	return c, nil
}

// WorkConversionDefault preserves legacy progress when switching to measured work.
func WorkConversionDefault(v Object) string {
	if v.Type != TypeWork && v.Type != TypeNonWork {
		switch v.Status {
		case StatusNotStarted:
			return "zero"
		case StatusCompleted:
			return "quantity"
		}
	}
	return ""
}

func RequiresProgressReset(v Object) bool {
	if v.Type != TypeWork || v.CompletedQuantity == "" {
		return false
	}
	done, _ := new(big.Rat).SetString(v.CompletedQuantity)
	return done == nil || done.Sign() > 0
}

func ApplyUpdate(current Object, actor string, input Update) (Object, error) {
	if !CanEdit(current, actor) {
		return Object{}, ErrForbidden
	}
	content := input.Content
	content.ParentID = current.ParentID
	content.SpaceID = current.SpaceID
	if input.SpaceID != nil {
		content.SpaceID = *input.SpaceID
	}
	content.Type = strings.TrimSpace(content.Type)
	for _, f := range []struct {
		value  *string
		update *string
		prior  string
	}{{&content.SourceDocument, input.Sources.SourceDocument, current.SourceDocument}, {&content.SourceRevision, input.Sources.SourceRevision, current.SourceRevision}, {&content.SourceItemNo, input.Sources.SourceItemNo, current.SourceItemNo}, {&content.SourcePages, input.Sources.SourcePages, current.SourcePages}, {&content.MaterialCode, input.Sources.MaterialCode, current.MaterialCode}} {
		if f.update == nil {
			*f.value = f.prior
		} else {
			*f.value = *f.update
		}
	}
	// Progress is absolute, and omission preserves already managed work.
	if input.CompletedQuantity != nil {
		content.CompletedQuantity = *input.CompletedQuantity
	} else if content.Type == TypeWork && current.Type == TypeWork {
		content.CompletedQuantity = current.CompletedQuantity
	} else {
		content.CompletedQuantity = ""
	}
	if content.Type == TypeWork && content.Quantity != "" && current.Type != TypeWork && (input.CompletedQuantity == nil || strings.TrimSpace(*input.CompletedQuantity) == "") {
		return Object{}, ErrInput
	}
	if content.Type == TypeNonWork && input.CompletedQuantity != nil && strings.TrimSpace(*input.CompletedQuantity) != "" {
		return Object{}, ErrInput
	}
	if current.Type == TypeWork && current.CompletedQuantity != "" && content.Type != TypeWork {
		if RequiresProgressReset(current) {
			return Object{}, ErrProgressRemoval
		}
		content.CompletedQuantity = ""
	}
	if content.Type == TypeWork && input.CompletedQuantity != nil && strings.TrimSpace(*input.CompletedQuantity) == "" && (content.Quantity != "" || current.CompletedQuantity != "") {
		return Object{}, ErrInput
	}
	c, err := Normalize(content)
	status := input.Status
	switch {
	case c.Type == TypeWork && c.CompletedQuantity != "":
		derived, e := WorkStatus(c.Quantity, c.CompletedQuantity)
		if e != nil {
			return Object{}, e
		}
		if status != "" && status != derived {
			return Object{}, ErrInput
		}
		status = derived
	case status == "":
		status = current.Status
	}
	if err != nil || !ValidStatus(status) || input.ExpectedVersion < 1 {
		return Object{}, ErrInput
	}
	if current.Version != input.ExpectedVersion {
		return Object{}, ErrConflict
	}
	if current.Content == c && current.Status == status {
		return current, nil
	}
	if current.Version >= maxObjectVersion {
		return Object{}, ErrConflict
	}
	current.Content = c
	current.Status = status
	current.Version++
	return current, nil
}
