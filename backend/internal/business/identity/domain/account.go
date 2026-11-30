// Package domain defines platform accounts independently of login protocols.
package domain

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalidIdentity = errors.New("invalid external identity")
var ErrInactiveAccount = errors.New("account inactive")

// ExternalIdentity is constructed from verified credentials and trusted provider configuration.
type ExternalIdentity struct{ Issuer, Provider, Subject string }

func (e ExternalIdentity) Valid() bool {
	for _, v := range []string{e.Issuer, e.Provider, e.Subject} {
		if v == "" || strings.TrimSpace(v) != v || !utf8.ValidString(v) || len(v) > 1024 {
			return false
		}
	}
	return true
}

type UserID string
