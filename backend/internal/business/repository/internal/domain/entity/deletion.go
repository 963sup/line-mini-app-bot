package entity

import (
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

const restorationWindow = 90 * 24 * time.Hour

func (r Repository) Delete(version int64, fullName string, now time.Time) (Repository, error) {
	if version < 1 || now.IsZero() || fullName != r.OwnerID+"/"+r.Slug {
		return Repository{}, ErrInput
	}
	if !r.ReadableState() || r.Version != version || version >= repository.MaxResourceNumber {
		return Repository{}, ErrConflict
	}
	r.DeletedAt = now.UTC()
	r.RestoreUntil = r.DeletedAt.Add(restorationWindow)
	r.PreviousStatus, r.Status = r.Status, "DELETED"
	r.Visibility, r.EnterpriseLinkRevision = Private, 0
	r.ViewerPermissions, r.InteractionGroupID = 0, ""
	r.Version++
	r.UpdatedAt = r.DeletedAt
	return r, nil
}

func (r Repository) Restore(version int64, slug string, now time.Time) (Repository, error) {
	if version < 1 || !ValidSlug(slug) || now.IsZero() {
		return Repository{}, ErrInput
	}
	if r.Status != "DELETED" || r.Version != version || version >= repository.MaxResourceNumber ||
		(r.PreviousStatus != "ACTIVE" && r.PreviousStatus != "ARCHIVED") ||
		r.DeletedAt.IsZero() || !r.RestoreUntil.Equal(r.DeletedAt.Add(restorationWindow)) ||
		now.Before(r.DeletedAt) || !now.Before(r.RestoreUntil) {
		return Repository{}, ErrConflict
	}
	r.Slug = slug
	r.Status, r.PreviousStatus = r.PreviousStatus, ""
	r.Visibility, r.EnterpriseLinkRevision = Private, 0
	r.DeletedAt, r.RestoreUntil = time.Time{}, time.Time{}
	r.Version++
	r.UpdatedAt = now.UTC()
	return r, nil
}
