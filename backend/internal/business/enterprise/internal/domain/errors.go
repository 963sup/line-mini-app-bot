package domain

import "errors"

var (
	ErrInvalid            = errors.New("invalid enterprise input")
	ErrLastOwner          = errors.New("enterprise requires an active owner")
	ErrMembershipConflict = errors.New("enterprise membership decision changed")
	ErrNotFound           = errors.New("enterprise operation is not available")
	ErrConflict           = errors.New("organization already belongs to another enterprise")
)
