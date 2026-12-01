package lineid

import (
	"regexp"
)

var idPattern = regexp.MustCompile(`^C[0-9a-f]{32}$`)

func ValidGroup(id string) bool { return idPattern.MatchString(id) }

var userPattern = regexp.MustCompile(`^U[a-f0-9]{32}$`)

func ValidUser(id string) bool { return userPattern.MatchString(id) }
