package authorization

import (
	"context"
	"errors"
	"regexp"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/resourceid"
)

var (
	ErrInvalid  = errors.New("invalid group binding request")
	ErrDenied   = errors.New("group binding approval unavailable")
	ErrConflict = errors.New("group binding request expired or changed")
)

// Binding identifies one request for a specific target within a LINE group.
type Binding struct {
	Group, Request, Actor, Kind, Target string
}

func (b Binding) Valid(action string) bool {
	if !ValidUUID(b.Actor) || !ValidUUID(b.Request) || (action != "request" && action != "approve") {
		return false
	}
	switch b.Kind {
	case "team":
		return ValidUUID(b.Target)
	case "repository":
		return resourceid.Valid(b.Target)
	default:
		return false
	}
}

// GroupMembershipCheckRequired signals that the signer must be verified outside the transaction.
type GroupMembershipCheckRequired struct {
	SignerID string
}

func (*GroupMembershipCheckRequired) Error() string { return "verify current LINE group membership" }

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func ValidUUID(id string) bool {
	return uuidPattern.MatchString(id) && id != "00000000-0000-0000-0000-000000000000"
}

// CompleteBinding retries the resource transaction once with external evidence
// for the signer selected by the first attempt. The retry rechecks the grant.
func CompleteBinding(ctx context.Context, group string, verify func(context.Context, string, string) (bool, error), commit func(string) error, denied, unavailable error) error {
	err := commit("")
	signer, required := err.(*GroupMembershipCheckRequired)
	if !required {
		return err
	}
	if verify == nil {
		return unavailable
	}
	user := signer.SignerID
	member, err := verify(ctx, group, user)
	if err != nil {
		return err
	}
	if !member {
		return denied
	}
	return commit(user)
}
