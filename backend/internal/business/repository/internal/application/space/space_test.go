package space

import (
	"context"
	"errors"
	"strings"
	"testing"

	spacedto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto/space"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	spaceentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/space"
)

type repoFake struct {
	r   repositoryentity.Repository
	err error
}

func (f repoFake) Get(context.Context, string, string) (repositoryentity.Repository, error) {
	return f.r, f.err
}

type storeFake struct {
	calls int
	name  string
}

func (f *storeFake) List(context.Context, repositoryentity.Repository, string, string) (spacedto.Page, error) {
	f.calls++
	return spacedto.Page{}, nil
}

func (f *storeFake) Get(context.Context, repositoryentity.Repository, string, string) (spaceentity.Space, error) {
	f.calls++
	return spaceentity.Space{}, nil
}

func (f *storeFake) Create(_ context.Context, _ repositoryentity.Repository, _, _, n string) (spaceentity.Space, error) {
	f.calls++
	f.name = n
	return spaceentity.Space{Name: n}, nil
}

func TestServiceAuthorityAndInput(t *testing.T) {
	r := repositoryentity.Repository{ID: strings.Repeat("a", 32), OwnerType: repositoryentity.OwnerUser, OwnerID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", Status: "ACTIVE"}
	for _, tc := range []struct {
		name, actor, key, title string
		repo                    repositoryentity.Repository
		repoErr, errorWant      error
	}{
		{"valid", "actor", "creation-key-12345", "  一樓  ", r, nil, nil},
		{"missing actor", "", "creation-key-12345", "name", r, nil, spaceentity.ErrNotFound},
		{"not member", "actor", "creation-key-12345", "name", r, repositoryentity.ErrNotFound, spaceentity.ErrNotFound},
		{"inactive", "actor", "creation-key-12345", "name", repositoryentity.Repository{ID: r.ID, OwnerType: r.OwnerType, OwnerID: r.OwnerID, Status: "INACTIVE"}, nil, spaceentity.ErrNotFound},
		{"blank", "actor", "creation-key-12345", " ", r, nil, spaceentity.ErrInput},
		{"long", "actor", "creation-key-12345", strings.Repeat("字", 121), r, nil, spaceentity.ErrInput},
		{"key", "actor", "short", "name", r, nil, spaceentity.ErrInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &storeFake{}
			s := Service{Repositories: repoFake{tc.repo, tc.repoErr}, Store: f}
			_, e := s.Create(context.Background(), tc.actor, r.ID, tc.key, tc.title)
			if !errors.Is(e, tc.errorWant) {
				t.Fatalf("error=%v want %v", e, tc.errorWant)
			}
			if tc.errorWant != nil && f.calls != 0 {
				t.Fatal("rejected request reached storage")
			}
			if tc.errorWant == nil && f.name != "一樓" {
				t.Fatal("name not normalized")
			}
		})
	}
}
