package enterprisehttp

import (
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/dto"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated"
)

func enterpriseLink(value enterprisedto.Link) generated.EnterpriseLink {
	return generated.EnterpriseLink{Id: value.ID, Name: value.Name}
}

func enterpriseLinkResponse(value *enterprisedto.Link, err error) (any, error) {
	if err != nil || value == nil {
		return nil, err
	}
	return enterpriseLink(*value), nil
}

func enterpriseLinks(values []enterprisedto.Link) []generated.EnterpriseLink {
	result := make([]generated.EnterpriseLink, 0, len(values))
	for _, value := range values {
		result = append(result, enterpriseLink(value))
	}
	return result
}

func enterpriseResponse(value *enterprisedto.Detail, err error) (any, error) {
	if err != nil || value == nil {
		return nil, err
	}
	teams := enterpriseLinks(value.Teams)
	status := generated.AuditHistoryStatusUnavailable
	for i := range teams {
		teams[i].AuditHistoryStatus = &status
	}
	return generated.Enterprise{
		AuditHistoryStatus: status,
		Id:                 value.ID, Name: value.Name, CanManage: value.CanManage, CanManageTeams: value.CanManageTeams,
		Organizations: enterpriseLinks(value.Organizations), AssignableOrganizations: enterpriseLinks(value.AssignableOrganizations), Teams: teams,
	}, nil
}
