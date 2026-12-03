package firestore

import (
	"fmt"
	"slices"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/authorization"
)

type DelegationReaders struct {
	BaseGrant        func(*firestore.Transaction, *firestore.DocumentRef, string, string) (authorization.RepositoryRole, int64, error)
	MemberGeneration func(*firestore.Transaction, *firestore.DocumentRef, string, string) (int64, error)
	ParentIDs        func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, error)
	TeamGeneration   func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) (int64, error)
	TeamPath         func(*firestore.Transaction, *firestore.DocumentRef, string, string) (map[string]string, error)
}

// OrganizationDelegations derives stable repository grant identifiers from current qualifications.
func (d DelegationReaders) OrganizationDelegations(tx *firestore.Transaction, root *firestore.DocumentRef, org, actor string) (string, map[string]string, error) {
	role, version, err := d.BaseGrant(tx, root, org, actor)
	if err != nil {
		return "", nil, err
	}
	generation, err := d.MemberGeneration(tx, root, org, actor)
	if err != nil || generation == 0 {
		return "", nil, err
	}
	if role.Allows(authorization.ManageRepositoryAccess) {
		return fmt.Sprintf("base/%d/%d", version, generation), nil, nil
	}
	candidates, err := d.ParentIDs(tx, root, "team", actor)
	if err != nil {
		return "", nil, err
	}
	slices.Sort(candidates)
	paths := map[string]string{}
	for _, id := range candidates {
		member, err := d.TeamGeneration(tx, root, id, org, actor)
		if err != nil {
			return "", nil, err
		}
		if member == 0 {
			continue
		}
		chain, err := d.TeamPath(tx, root, org, id)
		if err != nil {
			return "", nil, err
		}
		for team, path := range chain {
			if _, exists := paths[team]; !exists {
				paths[team] = fmt.Sprintf("%d/%d/%s", generation, member, path)
			}
		}
	}
	return "", paths, nil
}
