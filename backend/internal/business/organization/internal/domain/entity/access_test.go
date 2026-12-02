package entity

import "github.com/963sup/line-mini-app-bot/internal/business/organization"

import "testing"

func TestAttachEnterprise(t *testing.T) {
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
			org := Organization{OwnerUserID: "owner", EnterpriseID: tc.current, Disabled: tc.disabled}
			got, err := org.AttachForOwner(tc.actor, "owner", "enterprise")
			if err != tc.want || err == nil && got.EnterpriseID != "enterprise" || err != nil && got.EnterpriseID != tc.current {
				t.Fatalf("enterprise ID %q, error %v", got.EnterpriseID, err)
			}
		})
	}
}
