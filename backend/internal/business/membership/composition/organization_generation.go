package composition

import "cloud.google.com/go/firestore"

// OrganizationMemberGeneration returns the current active qualification, or zero.
func (s *Membership) OrganizationMemberGeneration(tx *firestore.Transaction, root *firestore.DocumentRef, org, actor string) (int64, error) {
	return s.store.OrganizationMemberGeneration(tx, root, org, actor)
}
