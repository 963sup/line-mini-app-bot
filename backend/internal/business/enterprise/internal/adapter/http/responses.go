package enterprisehttp

import (
	enterprisecontract "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/dto"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func enterpriseLink(value enterprisecontract.Link) publicapi.EnterpriseLink {
	return publicapi.EnterpriseLink{Id: value.ID, Name: value.Name}
}

func enterpriseLinkResponse(value *enterprisecontract.Link, err error) (any, error) {
	if err != nil || value == nil {
		return nil, err
	}
	return enterpriseLink(*value), nil
}

func enterpriseLinks(values []enterprisecontract.Link) []publicapi.EnterpriseLink {
	result := make([]publicapi.EnterpriseLink, 0, len(values))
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
	teamStatus := publicapi.AuditHistoryStatusUnavailable
	for i := range teams {
		teams[i].AuditHistoryStatus = &teamStatus
	}
	auditStatus := publicapi.ScopeAuditHistoryStatusUnavailable
	if value.CanManage {
		auditStatus = publicapi.ScopeAuditHistoryStatusAvailable
	}
	return publicapi.Enterprise{
		AuditHistoryStatus: auditStatus,
		Id:                 value.ID, Name: value.Name, CanManage: value.CanManage, CanManageTeams: value.CanManageTeams,
		Organizations: enterpriseLinks(value.Organizations), AssignableOrganizations: enterpriseLinks(value.AssignableOrganizations), Teams: teams,
	}, nil
}
