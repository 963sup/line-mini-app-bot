package application

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/milestone"
	"regexp"

	milestoneport "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/application/port"
	milestonedomain "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Service struct {
	Repositories milestoneport.Repositories
	Store        milestoneport.Store
}

func (s *Service) scope(ctx context.Context, actor, id string) (repository.ContentScope, error) {
	if s == nil || s.Repositories == nil || s.Store == nil {
		return repository.ContentScope{}, milestonedomain.ErrUnavailable
	}
	r, e := s.Repositories.ContentScope(ctx, actor, id)
	if errors.Is(e, repository.ErrNotFound) {
		return repository.ContentScope{}, milestonedomain.ErrNotFound
	}
	return r, e
}

func (s *Service) List(ctx context.Context, actor, rid, cursor string) (milestone.Page, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return milestone.Page{}, e
	}
	if len(cursor) > 1024 {
		return milestone.Page{}, milestonedomain.ErrInput
	}
	return s.Store.ListMilestones(ctx, r, actor, cursor)
}

func (s *Service) Get(ctx context.Context, actor, rid, id string) (milestone.Milestone, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return milestone.Milestone{}, e
	}
	if !repository.ValidResourceID(id) {
		return milestone.Milestone{}, milestonedomain.ErrNotFound
	}
	return s.Store.GetMilestone(ctx, r, actor, id)
}

func (s *Service) Create(ctx context.Context, actor, rid, key string, c milestone.Content) (milestone.Milestone, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return milestone.Milestone{}, e
	}
	c, e = milestonedomain.Normalize(c)
	if e != nil || !creationKey.MatchString(key) {
		return milestone.Milestone{}, milestonedomain.ErrInput
	}
	return s.Store.CreateMilestone(ctx, r, actor, key, c)
}

func (s *Service) Update(ctx context.Context, actor, rid, id string, input milestone.Update) (milestone.Milestone, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return milestone.Milestone{}, e
	}
	if !repository.ValidResourceID(id) {
		return milestone.Milestone{}, milestonedomain.ErrNotFound
	}
	return s.Store.UpdateMilestone(ctx, r, actor, id, input)
}
