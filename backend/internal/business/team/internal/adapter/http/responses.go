package teamhttp

import (
	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/dto"
)

import (
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func teamResponse(value *teamdto.Listing, err error) (any, error) {
	if err != nil || value == nil {
		return nil, err
	}
	teams := make([]publicapi.OrganizationTeamOption, 0, len(value.Teams))
	for _, option := range value.Teams {
		teams = append(teams, publicapi.OrganizationTeamOption{AuditHistoryStatus: publicapi.AuditHistoryStatusUnavailable, TeamId: option.ID, Name: option.Name, ManagementScope: option.ManagementScope})
	}
	return publicapi.OrganizationTeamsResponse{Teams: teams, CanBindTeam: value.CanBindTeam}, nil
}
