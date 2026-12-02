package entity

import "testing"

func TestTypedOwnerIdentity(t *testing.T) {
	for _, tc := range []struct {
		id                 string
		user, organization bool
	}{
		{"8a31f150-c8ce-4704-bb82-6e573a8da9ef", true, true},
		{"8a31f150-c8ce-1704-bb82-6e573a8da9ef", false, true},
		{"U0123456789abcdef0123456789abcdef", false, false},
		{"0123456789abcdef0123456789abcdef", false, false},
	} {
		if ValidTypedOwner("user", tc.id) != tc.user || ValidTypedOwner("organization", tc.id) != tc.organization || ValidTypedOwner("unknown", tc.id) {
			t.Fatalf("owner kind validation for %q", tc.id)
		}
	}
}
