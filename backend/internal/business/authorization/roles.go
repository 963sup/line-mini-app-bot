// Package authorization exposes role and permission contracts for business modules.
package authorization

// RepositoryRole is the access level of an actor in one repository.
type RepositoryRole string

const (
	RoleRead     RepositoryRole = "read"
	RoleTriage   RepositoryRole = "triage"
	RoleModerate RepositoryRole = "moderate"
	RoleWrite    RepositoryRole = "write"
	RoleMaintain RepositoryRole = "maintain"
	RoleAdmin    RepositoryRole = "admin"
)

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
)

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
	case ViewRepository, OpenIssue:
		minimum = RoleRead
	case TriageIssues:
		minimum = RoleTriage
	case ManageMilestones, ManageLabels:
		minimum = RoleModerate
	case WriteRepositoryContent:
		minimum = RoleWrite
	case MaintainRepository:
		minimum = RoleMaintain
	case ManageRepositoryAccess:
		minimum = RoleAdmin
	default:
		return false
	}
	return role.level() >= minimum.level()
}
