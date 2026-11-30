package domain

import (
	"errors"
	"regexp"
	"strings"
)

var ErrInvalidSlug = errors.New("invalid topic slug")

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type Slug struct{ value string }

func ParseSlug(input string) (Slug, error) {
	value := strings.ToLower(strings.TrimSpace(input))
	if len(value) > 50 || !slugPattern.MatchString(value) {
		return Slug{}, ErrInvalidSlug
	}
	return Slug{value: value}, nil
}

func (s Slug) String() string { return s.value }
