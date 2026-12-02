package organizationhttp

import (
	organizationdto "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/application/dto"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/domain/entity"
)

import (
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func organizationResponse(value *organizationentity.Organization, err error) (any, error) {
	if err != nil || value == nil {
		return nil, err
	}
	return publicapi.Organization{Name: value.Name, OrganizationId: value.ID, OwnerUserId: value.OwnerUserID}, nil
}

// contextResponse keeps the public HTTP schema outside the application DTOs.
func contextResponse(value *organizationdto.Context, err error) (any, error) {
	if err != nil || value == nil {
		return nil, err
	}
	result := publicapi.OrganizationContext{
		CanCreateEnterprise: value.CanCreateEnterprise, CanSwitch: value.CanSwitch,
	}
	if value.Enterprises != nil {
		result.Enterprises = make([]publicapi.EnterpriseLink, 0, len(value.Enterprises))
	}
	if value.Groups != nil {
		result.Groups = make([]publicapi.OrganizationGroup, 0, len(value.Groups))
	}
	for _, e := range value.Enterprises {
		result.Enterprises = append(result.Enterprises, publicapi.EnterpriseLink{Id: e.ID, Name: e.Name})
	}
	for _, g := range value.Groups {
		group := publicapi.OrganizationGroup{EnterpriseId: g.EnterpriseID, Label: g.Label}
		if g.Organizations != nil {
			group.Organizations = make([]publicapi.OrganizationOption, 0, len(g.Organizations))
		}
		for _, o := range g.Organizations {
			group.Organizations = append(group.Organizations, publicapi.OrganizationOption{OrganizationId: o.ID, Name: o.Name, Detail: o.Detail})
		}
		result.Groups = append(result.Groups, group)
	}
	if value.Selected != nil {
		result.Selected = &publicapi.SelectedOrganization{OrganizationId: value.Selected.ID, Name: value.Selected.Name, GroupLabel: value.Selected.GroupLabel}
	}
	return result, nil
}
