package domain

import "errors"

var (
	ErrInvalid  = errors.New("invalid team resource input")
	ErrNotFound = errors.New("team resource not found")
	ErrConflict = errors.New("conflicting team management")
)
