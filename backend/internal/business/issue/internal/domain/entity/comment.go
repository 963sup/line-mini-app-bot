package entity

import (
	"strings"
	"unicode/utf8"
)

func NormalizeComment(body string) (string, error) {
	body = strings.TrimSpace(body)
	if !utf8.ValidString(body) || body == "" || utf8.RuneCountInString(body) > 4000 {
		return "", ErrInput
	}
	return body, nil
}
