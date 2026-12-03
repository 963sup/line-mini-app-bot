package application

import (
	"context"
	"errors"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	"regexp"

	authorizationapp "github.com/963sup/line-mini-app-bot/internal/business/authorization"

	projectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Service struct {
	ChangeAccess          func(context.Context, projectApplicationPort.Scope, string, projectDomainEntity.AccessChange) error
	AuthorizeOrganization func(context.Context, string, string) error

	Sources projectApplicationPort.Sources
	Store   projectApplicationPort.Store
}

func (s *Service) authorizeOwnerScope(ctx context.Context, actor, ownerType, id string) (projectApplicationPort.Scope, error) {
	if s == nil || s.Sources == nil || s.Store == nil {
		return projectApplicationPort.Scope{}, projectDomainEntity.ErrUnavailable
	}
	scope := projectApplicationPort.Scope{OwnerType: ownerType, OwnerID: id, Actor: actor}
	if ownerType == "organization" && projectDomainEntity.ValidTypedOwner("organization", scope.OwnerID) {
		if s.AuthorizeOrganization == nil {
			return scope, projectDomainEntity.ErrUnavailable
		}
		return scope, s.AuthorizeOrganization(ctx, actor, scope.OwnerID)
	}
	if projectDomainEntity.ValidTypedOwner(ownerType, scope.OwnerID) && ownerType == "user" {
		owner := authorizationapp.OwnerScope{Type: authorizationapp.Personal, OwnerID: scope.OwnerID}
		allowed, _ := owner.Participates(actor, nil)
		if !allowed {
			return projectApplicationPort.Scope{}, projectcontract.ErrNotFound
		}
		return scope, nil
	}
	return scope, projectcontract.ErrNotFound
}

func (s *Service) projectScope(actor, ownerType, id string) (projectApplicationPort.Scope, error) {
	if s == nil || s.Sources == nil || s.Store == nil {
		return projectApplicationPort.Scope{}, projectDomainEntity.ErrUnavailable
	}
	if !projectDomainEntity.ValidTypedOwner(ownerType, id) {
		return projectApplicationPort.Scope{}, projectcontract.ErrNotFound
	}
	return projectApplicationPort.Scope{OwnerType: ownerType, OwnerID: id, Actor: actor}, nil
}

func (s *Service) progress(ctx context.Context, r projectApplicationPort.Scope, p *projectDomainEntity.Project) error {
	defaultID := p.DefaultRepositoryID
	p.SourceAvailable = false
	p.IssueCount, p.CompletedIssueCount = 0, 0
	if defaultID != "" {
		_, err := s.Sources.Authorize(ctx, r.Actor, defaultID, r.OwnerType, r.OwnerID)
		if err == nil {
			err = s.Store.Progress(ctx, r, p)
			if err != nil && !errors.Is(err, projectDomainEntity.ErrSourceUnavailable) {
				return err
			}
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		p.SourceAvailable = err == nil
		if !p.SourceAvailable {
			p.DefaultRepositoryID = ""
			p.IssueCount, p.CompletedIssueCount = 0, 0
		}
	}
	links := p.LinkedRepositoryIDs
	p.LinkedRepositoryIDs = []string{}
	for _, id := range links {
		if id == defaultID {
			if p.SourceAvailable {
				p.LinkedRepositoryIDs = append(p.LinkedRepositoryIDs, id)
			}
			continue
		}
		if _, err := s.Sources.Authorize(ctx, r.Actor, id, "", ""); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return err
			}
			continue
		}
		p.LinkedRepositoryIDs = append(p.LinkedRepositoryIDs, id)
	}
	return nil
}

// committed returns the write outcome even when optional progress cannot be read.
func (s *Service) committed(ctx context.Context, r projectApplicationPort.Scope, p projectDomainEntity.Project, err error) (projectDomainEntity.Project, error) {
	if err != nil {
		return p, err
	}
	if err := s.progress(ctx, r, &p); err != nil {
		p.DefaultRepositoryID = ""
		p.LinkedRepositoryIDs = []string{}
		p.SourceAvailable = false
		p.IssueCount, p.CompletedIssueCount = 0, 0
	}
	return p, nil
}

func (s *Service) List(ctx context.Context, actor, ownerType, ownerID, cursor string) (projectApplicationDto.Page, error) {
	r, e := s.projectScope(actor, ownerType, ownerID)
	if e != nil {
		return projectApplicationDto.Page{}, e
	}
	if len(cursor) > 1024 {
		return projectApplicationDto.Page{}, projectDomainEntity.ErrInput
	}
	page, err := s.Store.List(ctx, r, actor, cursor)
	if err != nil {
		return projectApplicationDto.Page{}, err
	}
	for i := range page.Items {
		if err = s.progress(ctx, r, &page.Items[i]); err != nil {
			return projectApplicationDto.Page{}, err
		}
	}
	return page, nil
}

func (s *Service) Get(ctx context.Context, actor, ownerType, ownerID, id string) (projectDomainEntity.Project, error) {
	r, e := s.projectScope(actor, ownerType, ownerID)
	if e != nil {
		return projectDomainEntity.Project{}, e
	}
	if !projectDomainEntity.ValidID(id) {
		return projectDomainEntity.Project{}, projectcontract.ErrNotFound
	}
	result, err := s.Store.Get(ctx, r, id)
	if err == nil {
		err = s.progress(ctx, r, &result)
	}
	return result, err
}

func (s *Service) Create(ctx context.Context, actor, ownerType, ownerID, key string, c projectDomainEntity.Content) (projectDomainEntity.Project, error) {
	r, e := s.authorizeOwnerScope(ctx, actor, ownerType, ownerID)
	if e != nil {
		return projectDomainEntity.Project{}, e
	}
	if c.CopyOwnerID != "" || c.CopyProjectID != "" {
		if c.SourceRepositoryID != "" || !projectDomainEntity.ValidID(c.CopyProjectID) || !projectDomainEntity.ValidTypedOwner(c.CopyOwnerType, c.CopyOwnerID) {
			return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
		}
	}
	if c.SourceRepositoryID != "" {
		if !projectDomainEntity.ValidID(c.SourceRepositoryID) {
			return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
		}
		if _, e = s.Sources.Authorize(ctx, actor, c.SourceRepositoryID, r.OwnerType, r.OwnerID); e != nil {
			return projectDomainEntity.Project{}, e
		}
	}
	r.SourceRepositoryID = c.SourceRepositoryID
	c, e = projectDomainEntity.Normalize(c)
	if e != nil || !creationKey.MatchString(key) {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
	}
	value, e := s.Store.Create(ctx, r, actor, key, c)
	return s.committed(ctx, r, value, e)
}

func (s *Service) Update(ctx context.Context, actor, ownerType, ownerID, id string, input projectDomainEntity.Update) (projectDomainEntity.Project, error) {
	r, e := s.projectScope(actor, ownerType, ownerID)
	if e != nil {
		return projectDomainEntity.Project{}, e
	}
	if !projectDomainEntity.ValidID(id) {
		return projectDomainEntity.Project{}, projectcontract.ErrNotFound
	}
	if input.ItemID != "" || input.ItemStatus != "" {
		if !projectDomainEntity.ValidID(input.ItemID) || (input.ItemStatus != "todo" && input.ItemStatus != "in_progress" && input.ItemStatus != "done") || input.LinkRepositoryID != "" || input.UnlinkRepositoryID != "" {
			return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
		}
	}
	if input.LinkRepositoryID != "" || input.UnlinkRepositoryID != "" {
		if input.LinkRepositoryID != "" && input.UnlinkRepositoryID != "" {
			return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
		}
		if input.LinkRepositoryID != "" {
			if !projectDomainEntity.ValidID(input.LinkRepositoryID) {
				return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
			}
			r.SelectedSource, e = s.Sources.Authorize(ctx, actor, input.LinkRepositoryID, "", "")
			if e != nil {
				return projectDomainEntity.Project{}, e
			}
		} else if !projectDomainEntity.ValidID(input.UnlinkRepositoryID) {
			return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
		}
	}
	value, e := s.Store.RunUpdate(ctx, r, id, func(work projectApplicationPort.UpdateWork) error {
		return updateProject(work, actor, input)
	})
	return s.committed(ctx, r, value, e)
}

func updateProject(work projectApplicationPort.UpdateWork, actor string, input projectDomainEntity.Update) error {
	current, err := work.Current()
	if err != nil {
		return err
	}
	updated, err := projectDomainEntity.ApplyUpdate(current, actor, input)
	if err != nil {
		return err
	}
	var writes projectApplicationPort.UpdateWrites
	if input.ItemID != "" {
		status, err := work.ItemStatus(input.ItemID)
		if err != nil {
			return err
		}
		if status != input.ItemStatus {
			if current.Version >= projectDomainEntity.MaxVersion {
				return projectDomainEntity.ErrConflict
			}
			writes.ItemID, writes.ItemStatus = input.ItemID, input.ItemStatus
			updated.Version = current.Version + 1
		}
	}
	linkID, add := input.LinkRepositoryID, true
	if linkID == "" {
		linkID, add = input.UnlinkRepositoryID, false
	}
	if linkID != "" {
		exists, err := work.RepositoryLinked(linkID)
		if err != nil {
			return err
		}
		if exists != add {
			if current.Version >= projectDomainEntity.MaxVersion {
				return projectDomainEntity.ErrConflict
			}
			if add {
				if err := work.CheckLinkSource(linkID); err != nil {
					return err
				}
			}
			writes.RepositoryID, writes.LinkRepository = linkID, add
			updated.Version = current.Version + 1
		}
	}
	return work.Save(actor, current, updated, writes)
}

func (s *Service) ListItems(ctx context.Context, actor, ownerType, ownerID, id, cursor string) (projectDomainEntity.ItemPage, error) {
	r, e := s.projectScope(actor, ownerType, ownerID)
	if e != nil {
		return projectDomainEntity.ItemPage{}, e
	}
	if !projectDomainEntity.ValidID(id) || len(cursor) > 1024 {
		return projectDomainEntity.ItemPage{}, projectDomainEntity.ErrInput
	}
	value, e := s.Store.Get(ctx, r, id)
	if e != nil {
		return projectDomainEntity.ItemPage{}, e
	}
	if value.DefaultRepositoryID == "" {
		return projectDomainEntity.ItemPage{Items: []projectDomainEntity.Item{}}, nil
	}
	if _, e = s.Sources.Authorize(ctx, actor, value.DefaultRepositoryID, r.OwnerType, r.OwnerID); e != nil {
		return projectDomainEntity.ItemPage{}, e
	}
	r.SourceRepositoryID = value.DefaultRepositoryID
	return s.Store.ListItems(ctx, r, actor, id, cursor)
}

func (s *Service) ChangeItem(ctx context.Context, actor, ownerType, ownerID, id, target string, add bool, version int64) (projectDomainEntity.Project, error) {
	r, e := s.projectScope(actor, ownerType, ownerID)
	if e != nil {
		return projectDomainEntity.Project{}, e
	}
	if !projectDomainEntity.ValidID(id) || !projectDomainEntity.ValidID(target) || version < 1 {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrInput
	}
	value, e := s.Store.Get(ctx, r, id)
	if e != nil {
		return projectDomainEntity.Project{}, e
	}
	if _, e = s.Sources.Authorize(ctx, actor, value.DefaultRepositoryID, r.OwnerType, r.OwnerID); e != nil {
		return projectDomainEntity.Project{}, e
	}
	r.SourceRepositoryID = value.DefaultRepositoryID
	result, e := s.Store.ChangeItem(ctx, r, actor, id, target, add, version)
	return s.committed(ctx, r, result, e)
}

// LookupVisibleOwnerID returns the owner ID through the actor-scoped read path.
func (s *Service) LookupVisibleOwnerID(ctx context.Context, actor, ownerType, ownerID, id string) (string, error) {
	item, err := s.Get(ctx, actor, ownerType, ownerID, id)
	if err != nil {
		return "", err
	}
	return item.OwnerID, nil
}

func (s *Service) ManageAccess(ctx context.Context, actor, kind, owner, id string, change *projectDomainEntity.AccessChange) (projectDomainEntity.Project, error) {
	r, err := s.projectScope(actor, kind, owner)
	if err != nil {
		return projectDomainEntity.Project{}, err
	}
	if !projectDomainEntity.ValidID(id) {
		return projectDomainEntity.Project{}, projectcontract.ErrNotFound
	}
	if change != nil {
		if s.ChangeAccess == nil {
			return projectDomainEntity.Project{}, projectDomainEntity.ErrUnavailable
		}
		return projectDomainEntity.Project{}, s.ChangeAccess(ctx, r, id, *change)
	}
	p, err := s.Store.Get(ctx, r, id)
	if err != nil {
		return projectDomainEntity.Project{}, err
	}
	if p.ViewerRole != projectDomainEntity.Admin {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrForbidden
	}
	return p, nil
}
