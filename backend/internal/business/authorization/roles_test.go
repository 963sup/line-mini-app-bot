package authorization

import "testing"

func TestRepositoryPermissionMatrix(t *testing.T) {
	roles := []RepositoryRole{"", "unknown", RoleRead, RoleTriage, RoleModerate, RoleWrite, RoleMaintain, RoleAdmin}
	// Each column is a documented role, from Read through Admin.
	cases := []struct {
		permission RepositoryPermission
		allowed    [6]bool
	}{
		{ViewRepository, [6]bool{true, true, true, true, true, true}},
		{ViewRepositoryCollaboration, [6]bool{true, true, true, true, true, true}},
		{EditOwnRepositoryContent, [6]bool{true, true, true, true, true, true}},
		{ChangeRepositoryArchive, [6]bool{false, false, false, false, false, true}},
		{OpenIssue, [6]bool{true, true, true, true, true, true}},
		{ParticipateInDiscussions, [6]bool{true, true, false, true, true, true}},
		{TriageIssues, [6]bool{false, true, true, true, true, true}},
		{ManageMilestones, [6]bool{false, false, true, true, true, true}},
		{ManageLabels, [6]bool{false, false, true, true, true, true}},
		{WriteRepositoryContent, [6]bool{false, false, false, true, true, true}},
		{MaintainRepository, [6]bool{false, false, false, false, true, true}},
		{ManageRepositoryAccess, [6]bool{false, false, false, false, false, true}},
	}
	for index, role := range roles {
		for _, tc := range cases {
			want := index >= 2 && tc.allowed[index-2]
			if got := role.Allows(tc.permission); got != want {
				t.Errorf("role %q permission %d = %v, want %v", role, tc.permission, got, want)
			}
			if got := role.Permissions().Allows(tc.permission); got != want {
				t.Errorf("role %q permission set %d = %v, want %v", role, tc.permission, got, want)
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
		collaboration, want RepositoryRole
	}{
		{personal, "owner", "", "", RoleAdmin},
		{personal, "guest", "", RoleWrite, RoleWrite},
		{personal, "guest", "", RoleAdmin, ""},
		{personal, "guest", "", "", ""},
		{organization, "owner", "owner", RoleRead, RoleAdmin},
		{organization, "guest", "owner", RoleModerate, RoleModerate},
		{organization, "guest", "owner", "", ""},
		{organization, "", "", RoleAdmin, ""},
		{OwnerScope{}, "guest", "guest", RoleAdmin, ""},
	} {
		if got := tc.scope.RepositoryRoleFor(tc.actor, tc.organizationOwner, tc.collaboration); got != tc.want {
			t.Errorf("%+v returned %q, want %q", tc, got, tc.want)
		}
	}
}
