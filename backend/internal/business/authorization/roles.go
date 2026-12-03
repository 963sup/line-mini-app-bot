// Package authorization exposes role and permission contracts for business modules.
package authorization

// RepositoryRole is the access level of an actor in one repository.
type RepositoryRole string

const (
	RoleNone     RepositoryRole = "none"
	RoleRead     RepositoryRole = "read"
	RoleTriage   RepositoryRole = "triage"
	RoleModerate RepositoryRole = "moderate"
	RoleWrite    RepositoryRole = "write"
	RoleMaintain RepositoryRole = "maintain"
	RoleAdmin    RepositoryRole = "admin"
)

func (role RepositoryRole) ValidOrganizationBase() bool {
	return role == RoleNone || role == RoleRead || role == RoleWrite || role == RoleAdmin
}

type RepositoryPermission uint8

const (
	ViewRepository RepositoryPermission = iota + 1
	TriageIssues
	ManageMilestones
	WriteRepositoryContent
	MaintainRepository
	ManageRepositoryAccess
	OpenIssue
	ParticipateInDiscussions
	ManageLabels
	ViewRepositoryCollaboration
	ViewRepositoryOverview
	EditOwnRepositoryContent
	ChangeRepositoryArchive
)

// RepositoryPermissions is the union of actions allowed by current repository grants.
type RepositoryPermissions uint16

func (permissions RepositoryPermissions) Allows(permission RepositoryPermission) bool {
	return permission > 0 && permission <= ChangeRepositoryArchive && permissions&(1<<permission) != 0
}

func (permissions RepositoryPermissions) Without(permission RepositoryPermission) RepositoryPermissions {
	return permissions &^ (1 << permission)
}

// RepositoryAudiencePermissions covers the overview, numbered resource locations, and
// collaboration content that omits protected data.
func RepositoryAudiencePermissions() RepositoryPermissions {
	return 1<<ViewRepositoryOverview | 1<<ViewRepositoryCollaboration
}

func (p RepositoryPermissions) Archived() RepositoryPermissions {
	return p & (1<<ViewRepository | 1<<ViewRepositoryOverview | 1<<ViewRepositoryCollaboration | 1<<ChangeRepositoryArchive)
}

func (role RepositoryRole) Permissions() RepositoryPermissions {
	var permissions RepositoryPermissions
	for permission := ViewRepository; permission <= ChangeRepositoryArchive; permission++ {
		if role.Allows(permission) {
			permissions |= 1 << permission
		}
	}
	return permissions
}

func (role RepositoryRole) level() int {
	switch role {
	case RoleRead:
		return 1
	case RoleTriage:
		return 2
	case RoleModerate:
		return 3
	case RoleWrite:
		return 4
	case RoleMaintain:
		return 5
	case RoleAdmin:
		return 6
	default:
		return 0
	}
}

func (role RepositoryRole) Valid() bool { return role.level() != 0 }

// Allows applies the repository permission matrix. Unknown values are denied.
func (role RepositoryRole) Allows(permission RepositoryPermission) bool {
	var minimum RepositoryRole
	switch permission {
	case ParticipateInDiscussions:
		return role.Valid() && role != RoleModerate
	case ViewRepository, ViewRepositoryCollaboration, ViewRepositoryOverview, OpenIssue, EditOwnRepositoryContent:
		minimum = RoleRead
	case TriageIssues:
		minimum = RoleTriage
	case ManageMilestones, ManageLabels:
		minimum = RoleModerate
	case WriteRepositoryContent:
		minimum = RoleWrite
	case MaintainRepository:
		minimum = RoleMaintain
	case ManageRepositoryAccess, ChangeRepositoryArchive:
		minimum = RoleAdmin
	default:
		return false
	}
	return role.level() >= minimum.level()
}
