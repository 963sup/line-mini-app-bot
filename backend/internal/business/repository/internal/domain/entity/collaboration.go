package entity

import (
	"regexp"

	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
)

type CollaborationAction string

const (
	GrantCollaboration  CollaborationAction = "grant"
	ChangeCollaboration CollaborationAction = "change_role"
	RevokeCollaboration CollaborationAction = "revoke"
)

const LegacyCollaborationVersion = "legacy"

var collaborationDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

func ValidCollaborationVersion(version string) bool {
	return version == LegacyCollaborationVersion || collaborationDigest.MatchString(version)
}

type Collaboration struct {
	UserID  string
	Role    auth.RepositoryRole
	Version string
}

type CollaborationPage struct {
	Items      []Collaboration
	NextCursor *string
}

type CollaborationChange struct {
	Action          CollaborationAction
	Target          string
	Role            auth.RepositoryRole
	RequestID       string
	ExpectedVersion string
}

func (c CollaborationChange) ValidFor(ownerType OwnerType) bool {
	if !auth.ValidUUID(c.RequestID) {
		return false
	}
	switch c.Action {
	case GrantCollaboration:
		if c.ExpectedVersion != "" {
			return false
		}
	case ChangeCollaboration:
		if !ValidCollaborationVersion(c.ExpectedVersion) {
			return false
		}
	case RevokeCollaboration:
		return c.Role == "" && ValidCollaborationVersion(c.ExpectedVersion)
	default:
		return false
	}
	return c.Role.Valid() && !c.Role.Allows(auth.ManageRepositoryAccess) &&
		(ownerType == OwnerOrganization || ownerType == OwnerUser && c.Role == auth.RoleWrite)
}

func (c CollaborationChange) Matches(current Collaboration) bool {
	if c.Action == GrantCollaboration {
		return current.Version == ""
	}
	return current.Version != "" && current.Version == c.ExpectedVersion
}
