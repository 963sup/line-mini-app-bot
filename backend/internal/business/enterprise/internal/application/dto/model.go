package dto

import "github.com/963sup/line-mini-app-bot/internal/business/enterprise"

type Detail struct {
	MembershipVersion       *int64
	ID                      string
	Name                    string
	CanManage               bool
	CanManageTeams          bool
	Organizations           []enterprise.Link
	AssignableOrganizations []enterprise.Link
	Teams                   []enterprise.Link
}
