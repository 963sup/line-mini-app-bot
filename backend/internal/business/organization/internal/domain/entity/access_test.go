package entity

import "github.com/963sup/line-mini-app-bot/internal/business/organization"

import "testing"

func TestCheckAffiliationOwner(t *testing.T) {
	for _, tc := range []struct {
		name, actor, current string
		disabled             bool
		want                 error
	}{
		{name: "owner", actor: "owner"},
		{name: "replay", actor: "owner", current: "enterprise"},
		{name: "foreign enterprise", actor: "owner", current: "other", want: organization.ErrConflict},
		{name: "member", actor: "member", want: organization.ErrNotFound},
		{name: "disabled", actor: "owner", disabled: true, want: organization.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			org := Organization{EnterpriseID: tc.current, Disabled: tc.disabled}
			if err := org.CheckAffiliationOwner(tc.actor, []string{"owner"}, "enterprise"); err != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
