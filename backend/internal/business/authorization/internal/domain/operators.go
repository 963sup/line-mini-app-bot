package domain

import (
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"strings"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"
)

type OperatorChange struct{ Action, User, Expected, Ticket, Request string }

func (c OperatorChange) Validate() error {
	if !authorization.ValidUUID(c.Request) || c.Expected == "" || strings.TrimSpace(c.Ticket) == "" {
		return errors.New("provide expected revision, ticket and change UUID")
	}
	validNomination := c.Action == "nominate" && identity.ValidUserID(c.User)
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
