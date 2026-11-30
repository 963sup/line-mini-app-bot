package domain_test

import (
	"testing"
	"time"

	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	wikimodel "github.com/963sup/line-mini-app-bot/internal/business/wiki/domain"
)

func TestRevisionAtVersionLimit(t *testing.T) {
	p := wikimodel.Page{AuthorID: "actor", Title: "title", Body: "body", Version: repositoryDomainEntity.MaxResourceNumber}
	if _, changed, err := p.Revise(p.Version, p.AuthorID, p.Title, p.Body, time.Time{}); changed || err != nil {
		t.Fatal("unchanged content at the limit should succeed")
	}
	if _, _, err := p.Revise(p.Version, p.AuthorID, p.Title, "different", time.Time{}); err != wikimodel.ErrLimit {
		t.Fatal("new revision would exceed the limit")
	}
	if _, _, err := p.Revise(p.Version-1, p.AuthorID, p.Title, p.Body, time.Time{}); err != wikimodel.ErrVersion {
		t.Fatal("stale version should conflict even for identical content")
	}
	if err := p.CheckCreationReplay("different actor", p.Title, p.Body); err != wikimodel.ErrReplay {
		t.Fatal("a different author cannot replay creation")
	}
}
