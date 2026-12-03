package command

import (
	"context"
	"errors"
	"testing"

	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/port"
	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/domain"
)

type commandStore struct {
	port.Store
	enterprise port.EnterpriseFacts
	attachErr  error
	writes     int
}

func (s *commandStore) RunOrganizationLink(_ context.Context, _, _ string, apply func(port.OrganizationLink) (*enterprisedto.OrganizationAffiliation, error)) (*enterprisedto.OrganizationAffiliation, error) {
	return apply(commandWork{s})
}

type commandWork struct{ store *commandStore }

func (w commandWork) Enterprise(string) (port.EnterpriseFacts, error) { return w.store.enterprise, nil }

func (w commandWork) AffiliationForOwner(actor string, change *enterprisedto.AffiliationChange) (*enterprisedto.OrganizationAffiliation, error) {
	if actor != "actor" {
		return nil, errors.New("wrong actor")
	}
	if w.store.attachErr != nil {
		return nil, w.store.attachErr
	}
	w.store.writes++
	return &enterprisedto.OrganizationAffiliation{Attached: true, Revision: 1}, nil
}

func TestEnterpriseCommandsOwnErrorsAndRejectWithoutWrites(t *testing.T) {
	for _, tc := range []struct {
		name          string
		active, owner bool
		attachErr     error
		want          error
	}{
		{name: "inactive enterprise link", owner: true, want: enterprise.ErrNotFound},
		{attachErr: enterprise.ErrNotFound, name: "inactive organization link", active: true, owner: true, want: enterprise.ErrNotFound},
		{name: "foreign enterprise", active: true, owner: true, attachErr: enterprise.ErrConflict, want: enterprise.ErrConflict},
		{name: "attach organization", active: true, owner: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &commandStore{enterprise: port.EnterpriseFacts{Active: tc.active, ActorIsOwner: tc.owner}, attachErr: tc.attachErr}
			value, err := OrganizationAffiliation(t.Context(), store, "actor", "enterprise", "organization", &enterprisedto.AffiliationChange{Attached: true})
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				if value != nil || store.writes != 0 {
					t.Fatal("denied operation exposed data or wrote state")
				}
			} else if value == nil || !value.Attached || value.Revision != 1 || store.writes != 1 {
				t.Fatal("successful operation did not commit its own result")
			}
		})
	}
}
