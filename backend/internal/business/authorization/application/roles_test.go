package application

import "testing"
import auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"

func TestRepositoryPermissionMatrix(t *testing.T) {
	roles := []auth.RepositoryRole{"", "unknown", auth.RoleRead, auth.RoleTriage, auth.RoleModerate, auth.RoleWrite, auth.RoleMaintain, auth.RoleAdmin}
	// Each column is a documented role, from Read through Admin.
	cases := []struct {
		permission auth.RepositoryPermission
		allowed    [6]bool
	}{
		{auth.ViewRepository, [6]bool{true, true, true, true, true, true}},
		{auth.OpenIssue, [6]bool{true, true, true, true, true, true}},
		{auth.ParticipateInDiscussions, [6]bool{true, true, false, true, true, true}},
		{auth.TriageIssues, [6]bool{false, true, true, true, true, true}},
		{auth.ManageMilestones, [6]bool{false, false, true, true, true, true}},
		{auth.ManageLabels, [6]bool{false, false, true, true, true, true}},
		{auth.WriteRepositoryContent, [6]bool{false, false, false, true, true, true}},
		{auth.MaintainRepository, [6]bool{false, false, false, false, true, true}},
		{auth.ManageRepositoryAccess, [6]bool{false, false, false, false, false, true}},
	}
	for index, role := range roles {
		for _, tc := range cases {
			want := index >= 2 && tc.allowed[index-2]
			if got := role.Allows(tc.permission); got != want {
				t.Errorf("role %q permission %d = %v, want %v", role, tc.permission, got, want)
			}
		}
		if role.Allows(0) || role.Allows(255) {
			t.Errorf("role %q allows an unknown permission", role)
		}
	}
}

func TestRepositoryRoleRelationships(t *testing.T) {
	personal := OwnerScope{Type: Personal, OwnerID: "owner"}
	organization := OwnerScope{Type: Organization, OwnerID: "org"}
	for _, tc := range []struct {
		scope               OwnerScope
		actor               string
		organizationOwner   string
		collaboration, want auth.RepositoryRole
	}{
		{personal, "owner", "", "", auth.RoleAdmin},
		{personal, "guest", "", auth.RoleWrite, auth.RoleWrite},
		{personal, "guest", "", auth.RoleAdmin, ""},
		{personal, "guest", "", "", ""},
		{organization, "owner", "owner", auth.RoleRead, auth.RoleAdmin},
		{organization, "guest", "owner", auth.RoleModerate, auth.RoleModerate},
		{organization, "guest", "owner", "", ""},
		{organization, "", "", auth.RoleAdmin, ""},
		{OwnerScope{}, "guest", "guest", auth.RoleAdmin, ""},
	} {
		if got := tc.scope.RepositoryRoleFor(tc.actor, tc.organizationOwner, tc.collaboration); got != tc.want {
			t.Errorf("%+v returned %q, want %q", tc, got, tc.want)
		}
	}
}
