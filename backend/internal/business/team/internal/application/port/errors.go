package port

import "errors"

var (
	ErrUnavailable = errors.New("group unavailable")
	ErrCursor      = errors.New("invalid group cursor")
)
