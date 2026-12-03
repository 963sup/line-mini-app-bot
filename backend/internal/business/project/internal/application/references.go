package application

import (
	"context"

	projectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

func (s *Service) loadProjectWithSourceScope(ctx context.Context, actor, ownerType, ownerID, pid string) (projectApplicationPort.Scope, projectDomainEntity.Project, error) {
	r, e := s.projectScope(actor, ownerType, ownerID)
	if e != nil {
		return projectApplicationPort.Scope{}, projectDomainEntity.Project{}, e
	}
	if !projectDomainEntity.ValidID(pid) {
		return projectApplicationPort.Scope{}, projectDomainEntity.Project{}, projectDomainEntity.ErrInput
	}
	p, e := s.Store.Get(ctx, r, pid)
	if e != nil {
		return projectApplicationPort.Scope{}, projectDomainEntity.Project{}, e
	}
	r.Sources = s.Sources
	r.DefaultRepositoryID = p.DefaultRepositoryID
	return r, p, nil
}

func (s *Service) ListItems(ctx context.Context, actor, ownerType, ownerID, pid, cursor string) (projectApplicationDto.ItemPage, error) {
	r, _, e := s.loadProjectWithSourceScope(ctx, actor, ownerType, ownerID, pid)
	if e != nil {
		return projectApplicationDto.ItemPage{}, e
	}
	if len(cursor) > 1024 {
		return projectApplicationDto.ItemPage{}, projectDomainEntity.ErrInput
	}
	return s.Store.ListItems(ctx, r, actor, pid, cursor)
}

func (s *Service) AddItem(ctx context.Context, actor, ownerType, ownerID, pid string, ref projectDomainEntity.Item, version int64) (projectDomainEntity.Project, error) {
	r, p, e := s.loadProjectWithSourceScope(ctx, actor, ownerType, ownerID, pid)
	if e != nil {
		return projectDomainEntity.Project{}, e
	}
	if !p.CanEdit(actor) {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrForbidden
	}
	if !projectDomainEntity.ValidItemSource(ref) || version < 1 {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
	}
	sourceID := ref.SourceRepositoryID
	expectedKind, expectedOwner := "", ""
	if sourceID == "" || sourceID == r.DefaultRepositoryID {
		sourceID = r.DefaultRepositoryID
		expectedKind, expectedOwner = r.OwnerType, r.OwnerID
	} else if !projectDomainEntity.ValidID(sourceID) {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
	}
	r.SelectedSource, e = s.Sources.Authorize(ctx, actor, sourceID, expectedKind, expectedOwner)
	if e != nil {
		return projectDomainEntity.Project{}, e
	}
	ref.SourceRepositoryID = sourceID
	result, e := s.Store.ChangeItem(ctx, r, actor, pid, ref, true, version)
	return s.committed(ctx, r, result, e)
}

func (s *Service) RemoveItem(ctx context.Context, actor, ownerType, ownerID, pid, itemID string, version int64) (projectDomainEntity.Project, error) {
	r, p, e := s.loadProjectWithSourceScope(ctx, actor, ownerType, ownerID, pid)
	if e != nil {
		return projectDomainEntity.Project{}, e
	}
	if !p.CanEdit(actor) {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrForbidden
	}
	if !projectDomainEntity.ValidID(itemID) || version < 1 {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
	}
	result, e := s.Store.ChangeItem(ctx, r, actor, pid, projectDomainEntity.Item{ID: itemID}, false, version)
	return s.committed(ctx, r, result, e)
}

// ItemState checks the current state, not the outcome of a past request.
func (s *Service) ItemState(ctx context.Context, actor, ownerType, ownerID, pid string, ref projectDomainEntity.Item, desired bool) (present, matches bool, err error) {
	r, p, err := s.loadProjectWithSourceScope(ctx, actor, ownerType, ownerID, pid)
	if err != nil {
		return false, false, err
	}
	if !p.CanEdit(actor) {
		return false, false, projectDomainEntity.ErrForbidden
	}
	if ref.ID != "" {
		if !projectDomainEntity.ValidID(ref.ID) || ref.SourceRepositoryID != "" || ref.SourceType != "" || ref.SourceID != "" {
			return false, false, projectDomainEntity.ErrInput
		}
	} else if !projectDomainEntity.ValidItemSource(ref) || !projectDomainEntity.ValidID(ref.SourceRepositoryID) {
		return false, false, projectDomainEntity.ErrInput
	}
	present, err = s.Store.ItemPresent(ctx, r, actor, pid, ref)
	return present, err == nil && present == desired, err
}
