// Package domain defines platform accounts independently of login protocols.
package domain

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidIdentity = errors.New("invalid external identity")
	ErrInactiveAccount = errors.New("account inactive")
)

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

var accountIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// ValidUserID recognizes the UUIDv4 issued when a platform account is created.
func ValidUserID(id string) bool { return accountIDPattern.MatchString(id) }
