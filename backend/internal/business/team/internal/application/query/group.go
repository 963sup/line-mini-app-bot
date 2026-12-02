package query

import (
	"context"

	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/dto"
	teamport "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/port"
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
)

type Service struct {
	Store      teamport.Store
	Membership teamport.Membership
}

func (s *Service) Get(ctx context.Context, user, id string) (teamentity.Group, error) {
	if !lineid.ValidGroup(id) || user == "" {
		return teamentity.Group{}, teamentity.ErrNotFound
	}
	r, err := s.Store.GetByID(ctx, id)
	if err != nil {
		return teamentity.Group{}, err
	}
	allowed, err := s.canReadGroup(ctx, user, r)
	if err != nil {
		return teamentity.Group{}, err
	}
	if !allowed {
		return teamentity.Group{}, teamentity.ErrNotFound
	}
	return r, nil
}

func (s *Service) List(ctx context.Context, user, cursor string) (teamdto.Page, error) {
	if user == "" {
		return teamdto.Page{}, teamentity.ErrNotFound
	}
	page, err := s.Store.Candidates(ctx, user, cursor)
	if err != nil {
		return teamdto.Page{}, err
	}
	items := make([]teamentity.Group, 0, len(page.Items))
	for _, r := range page.Items {
		allowed, err := s.canReadGroup(ctx, user, r)
		if err != nil {
			return teamdto.Page{}, err
		}
		if allowed {
			items = append(items, r)
		}
	}
	page.Items = items
	return page, nil
}

func (s *Service) canReadGroup(ctx context.Context, user string, r teamentity.Group) (bool, error) {
	if r.Status != "ACTIVE" {
		return false, nil
	}
	if s.Membership == nil {
		return false, teamport.ErrUnavailable
	}
	return s.Membership.IsMember(ctx, r.GroupID, user)
}
