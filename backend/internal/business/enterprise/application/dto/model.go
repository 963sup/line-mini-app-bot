package dto

type Link struct {
	ID   string
	Name string
}

type Detail struct {
	MembershipVersion       *int64
	ID                      string
	Name                    string
	CanManage               bool
	CanManageTeams          bool
	Organizations           []Link
	AssignableOrganizations []Link
	Teams                   []Link
}

// Scope supplies display and lifecycle facts without exposing the enterprise document.
type Scope struct {
	Name     string
	Disabled bool
}
