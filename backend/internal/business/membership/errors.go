package membership

import "errors"

var (
 // ErrForbidden indicates that the current relationship does not authorize the operation.
 ErrForbidden = errors.New("membership invitation forbidden")
 // ErrInvalidIdentity indicates a missing or malformed resource or actor identifier.
 ErrInvalidIdentity = errors.New("invalid membership identity")
)
