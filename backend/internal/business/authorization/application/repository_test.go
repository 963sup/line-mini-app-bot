package application

import (
	"errors"
	"testing"
)

func TestOwnerQualification(t *testing.T) {
	lookupError := errors.New("unavailable")
	for _, tc := range []struct {
		name         string
		scope        OwnerScope
		actor        string
		member       bool
		err          error
		want, lookup bool
	}{
		{"own", OwnerScope{Personal, "a"}, "a", false, nil, true, false},
		{"other personal", OwnerScope{Personal, "a"}, "b", true, nil, false, false},
		{"org member", OwnerScope{Organization, "org"}, "b", true, nil, true, true},
		{"revoked", OwnerScope{Organization, "org"}, "b", false, nil, false, true},
		{"lookup failure", OwnerScope{Organization, "org"}, "b", false, lookupError, false, true},
		{"unknown kind", OwnerScope{"", "org"}, "b", true, nil, false, false},
		{"missing actor", OwnerScope{Organization, "org"}, "", true, nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			allowed, err := tc.scope.Allows(tc.actor, Read, OrganizationFacts{Member: func(id, user string) (bool, error) {
				called = true
				if id != tc.scope.OwnerID || user != tc.actor {
					t.Fatal("wrong lookup scope")
				}
				return tc.member, tc.err
			}})
			if allowed != tc.want || !errors.Is(err, tc.err) || called != tc.lookup {
				t.Fatalf("allowed=%v err=%v lookup=%v", allowed, err, called)
			}
		})
	}
}

func TestRepositoryActionQualifications(t *testing.T) {
	scope := OwnerScope{Type: Organization, OwnerID: "org"}
	facts := OrganizationFacts{Member: func(string, string) (bool, error) { return true, nil }, Owner: func(string) (string, error) { return "owner", nil }}
	for _, tc := range []struct {
		actor   string
		action  RepositoryAction
		allowed bool
	}{
		{"member", Read, true}, {"member", Contribute, true}, {"member", Manage, false}, {"owner", Manage, true}, {"owner", 0, false},
	} {
		got, err := scope.Allows(tc.actor, tc.action, facts)
		if err != nil || got != tc.allowed {
			t.Fatalf("%s action %d: %v %v", tc.actor, tc.action, got, err)
		}
	}
	got, err := scope.Allows("member", Contribute, OrganizationFacts{})
	if got || !errors.Is(err, ErrFactsUnavailable) {
		t.Fatalf("missing facts: %v %v", got, err)
	}
}
