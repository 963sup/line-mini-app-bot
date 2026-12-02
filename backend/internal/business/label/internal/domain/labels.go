package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/963sup/line-mini-app-bot/internal/business/label"
)

var ErrInput = label.ErrInput

var ErrNotFound = label.ErrNotFound

var ErrStaleName = errors.New("label name has changed")

var ErrNameConflict = errors.New("label name already exists")

var ErrCreationConflict = errors.New("label creation key conflict")

var ErrUnavailable = errors.New("label storage unavailable")

func NormalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 40 {
		return "", ErrInput
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", ErrInput
		}
	}
	return name, nil
}

func NameKey(name string) string { return strings.ToLower(name) }
