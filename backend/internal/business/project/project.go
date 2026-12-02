// Package project defines the operations and source facts shared at the Project boundary.
package project

import "errors"

// ErrNotFound conceals projects that are absent or unavailable to the actor.
var ErrNotFound = errors.New("project not found")

// ObjectProgress is the Object projection needed to hydrate a project reference.
type ObjectProgress struct {
	Name, Type, Quantity, Unit, CompletedQuantity, Status string
	Version                                               int64
}
