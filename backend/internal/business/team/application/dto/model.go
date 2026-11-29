package dto

type Option struct {
	ID              string
	Name            string
	ManagementScope string
}

type Listing struct {
	Teams       []Option
	CanBindTeam bool
}

type LinkedTeam struct {
	TeamID          string
	Name            string
	ManagementScope string
	ManagementID    string
}
