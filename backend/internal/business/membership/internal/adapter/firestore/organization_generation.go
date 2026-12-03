package membershipdb

import "cloud.google.com/go/firestore"

// OrganizationMemberGeneration returns the current active qualification, or zero.
func (s Store) OrganizationMemberGeneration(tx *firestore.Transaction, root *firestore.DocumentRef, org, actor string) (int64, error) {
	q, err := s.parentQualification(tx, root, "organization", org, actor)
	if err != nil || !q.ActiveFor("organization") {
		return 0, err
	}
	return q.Generation, nil
}
