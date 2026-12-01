package domain

import (
	"errors"
	"regexp"
	"strings"

	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func ValidUUID(id string) bool {
	return uuidPattern.MatchString(id) && id != "00000000-0000-0000-0000-000000000000"
}

type OperatorChange struct{ Action, User, Expected, Ticket, Request string }

func (c OperatorChange) Validate() error {
	if !ValidUUID(c.Request) || c.Expected == "" || strings.TrimSpace(c.Ticket) == "" {
		return errors.New("provide expected revision, ticket and change UUID")
	}
	validNomination := c.Action == "nominate" && identitydomain.ValidUserID(c.User)
	validRevocation := c.Action == "revoke" && c.User == ""
	if !validNomination && !validRevocation {
		return errors.New("choose nominate with a valid user, or revoke without a user")
	}
	return nil
}

func (c OperatorChange) CheckRevision(current string) error {
	if c.Expected != current {
		return errors.New("nomination changed; inspect its current revision")
	}
	if c.Action == "revoke" && current == "none" {
		return errors.New("no nomination to revoke")
	}
	return nil
}
