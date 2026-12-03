package repository

import (
	"context"
	"errors"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"
)

// disclosure records the repository scope and public bylines used to prepare one response.
type disclosure struct {
	verify  func(context.Context, map[string]identity.Attribution, map[string]struct{}) error
	readers map[string]struct{}
	authors map[string]identity.Attribution
}
type disclosureKey struct{}

func WithDisclosure(ctx context.Context) (context.Context, func(context.Context) (bool, error)) {
	d := &disclosure{}
	return context.WithValue(ctx, disclosureKey{}, d), d.verifyDelivery
}

func SetDisclosureCheck(ctx context.Context, verify func(context.Context, map[string]identity.Attribution, map[string]struct{}) error) {
	if d, _ := ctx.Value(disclosureKey{}).(*disclosure); d != nil {
		d.verify = verify
	}
}

func RecordByline(ctx context.Context, id string, byline *identity.Attribution) {
	if byline == nil {
		return
	}
	if d, _ := ctx.Value(disclosureKey{}).(*disclosure); d != nil {
		if d.authors == nil {
			d.authors = make(map[string]identity.Attribution)
		}
		d.authors[id] = *byline
	}
}

// RecordRepositoryReader requires continued repository read access before a response discloses the account's assignment.
func RecordRepositoryReader(ctx context.Context, id string) {
	if d, _ := ctx.Value(disclosureKey{}).(*disclosure); d != nil {
		if d.readers == nil {
			d.readers = map[string]struct{}{}
		}
		d.readers[id] = struct{}{}
	}
}

func (d *disclosure) verifyDelivery(ctx context.Context) (bool, error) {
	if d.verify == nil {
		return false, nil
	}
	err := d.verify(ctx, d.authors, d.readers)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
