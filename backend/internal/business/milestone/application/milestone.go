package application

import (
	"context"
	"errors"
	"regexp"

	milestonedto "github.com/963sup/line-mini-app-bot/internal/business/milestone/application/dto"
	milestoneport "github.com/963sup/line-mini-app-bot/internal/business/milestone/application/port"
	milestonedomain "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Service struct {
	Repositories milestoneport.Repositories
	Store        milestoneport.Store
}

func (s *Service) scope(ctx context.Context, actor, id string) (repositorydto.ContentScope, error) {
	if s == nil || s.Repositories == nil || s.Store == nil {
		return repositorydto.ContentScope{}, milestonedomain.ErrUnavailable
	}
	r, e := s.Repositories.ContentScope(ctx, actor, id)
	if errors.Is(e, repositoryentity.ErrNotFound) {
		return repositorydto.ContentScope{}, milestonedomain.ErrNotFound
	}
	return r, e
}

func (s *Service) List(ctx context.Context, actor, rid, cursor string) (milestonedto.Page, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return milestonedto.Page{}, e
	}
	if len(cursor) > 1024 {
		return milestonedto.Page{}, milestonedomain.ErrInput
	}
	return s.Store.ListMilestones(ctx, r, actor, cursor)
}

func (s *Service) Get(ctx context.Context, actor, rid, id string) (milestonedomain.Milestone, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return milestonedomain.Milestone{}, e
	}
	if !repositoryentity.ValidID(id) {
		return milestonedomain.Milestone{}, milestonedomain.ErrNotFound
	}
	return s.Store.GetMilestone(ctx, r, actor, id)
}

func (s *Service) Create(ctx context.Context, actor, rid, key string, c milestonedomain.Content) (milestonedomain.Milestone, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return milestonedomain.Milestone{}, e
	}
	c, e = milestonedomain.Normalize(c)
	if e != nil || !creationKey.MatchString(key) {
		return milestonedomain.Milestone{}, milestonedomain.ErrInput
	}
	return s.Store.CreateMilestone(ctx, r, actor, key, c)
}

func (s *Service) Update(ctx context.Context, actor, rid, id string, input milestonedomain.Update) (milestonedomain.Milestone, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return milestonedomain.Milestone{}, e
	}
	if !repositoryentity.ValidID(id) {
		return milestonedomain.Milestone{}, milestonedomain.ErrNotFound
	}
	return s.Store.UpdateMilestone(ctx, r, actor, id, input)
}
