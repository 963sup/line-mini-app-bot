// Package object defines values exchanged with the Object module.
package object

import (
	"errors"
	"time"
)

var (
	ErrProgressRemoval  = errors.New("completed work cannot become non-work")
	ErrInput            = errors.New("invalid object input")
	ErrNotFound         = errors.New("object not found")
	ErrForbidden        = errors.New("only the creator may update this object")
	ErrConflict         = errors.New("object version conflict")
	ErrCreationConflict = errors.New("object creation key conflict")
	ErrUnavailable      = errors.New("object storage unavailable")
)

const (
	TypeWork         = "work"
	TypeNonWork      = "non_work"
	StatusNotStarted = "not_started"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
)

type Content struct {
	ParentID          string
	SpaceID           string
	Name              string
	Description       string
	Type              string
	Quantity          string
	Unit              string
	SourceDocument    string
	SourceRevision    string
	SourceItemNo      string
	SourcePages       string
	MaterialCode      string
	CompletedQuantity string
}

// ReferenceSnapshot is the Object-owned data exposed to references in other contexts.
type ReferenceSnapshot struct {
	Name, Type, Quantity, Unit, CompletedQuantity, Status string
	Version                                               int64
}

type Object struct {
	ViewerCanEdit              bool
	TemplateID, TemplateNodeID string
	TemplateVersion            int64
	Content
	ID, RepositoryID, CreatorID, Status string
	Version                             int64
	CreatedAt, UpdatedAt                time.Time
}

type SourceUpdate struct{ SourceDocument, SourceRevision, SourceItemNo, SourcePages, MaterialCode *string }

type Update struct {
	Content
	ActorDisplayName  string // Authenticated identity metadata; never populated from the update body.
	ExpectedVersion   int64
	CompletedQuantity *string
	SpaceID           *string
	Sources           SourceUpdate
}

// TemplateNode contains creation defaults for an Object. IDs are local to the version.
type TemplateNode struct {
	ID, ParentID            string
	Name, Description, Type string
	Quantity, Unit          string
}

// Template is a published snapshot of one template version.
type Template struct {
	ID, RepositoryID, Name, CreatorID string
	Version                           int64
	Nodes                             []TemplateNode
	CreatedAt                         time.Time
}

type TemplateCreation struct {
	TemplateID  string
	BaseVersion int64
	Name        string
	Nodes       []TemplateNode
}

type TemplatePage struct {
	Items      []Template
	NextCursor string
}

type TemplateInstanceNode struct{ ObjectID, ParentID, Name string }

type TemplateInstance struct {
	Nodes           []TemplateInstanceNode
	RootObjectID    string
	ObjectIDs       []string
	TemplateID      string
	TemplateVersion int64
}
