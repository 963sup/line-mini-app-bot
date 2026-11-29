package membershipdb

import (
	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// OrganizationMember reads the independent authority within the caller's
// transaction. Missing or inactive qualifications never fall back to legacy.
func OrganizationMember(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID, actor string) (bool, error) {
	q, err := parentQualification(tx, root, "organization", organizationID, actor)
	return q.ActiveFor("organization"), err
}

// TeamMember checks the team relationship and the exact generation of the
// qualification from which it derives. Team supplies the management scope
// from the same transaction.
func TeamMember(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, parentKind, parentID, actor string) (bool, error) {
	q, err := readQualification(tx, root, "team", teamID, actor)
	if err != nil || !q.ActiveFor("team") || q.ParentKind != parentKind || q.ParentID != parentID {
		return false, err
	}
	p, err := parentQualification(tx, root, parentKind, parentID, actor)
	return q.MatchesParent(parentKind, parentID, p), err
}

func parentQualification(tx *firestore.Transaction, root *firestore.DocumentRef, kind, id, actor string) (domain.Qualification, error) {
	if (kind != "organization" && kind != "enterprise") || len(id) != 36 || uuid.Validate(id) != nil {
		return domain.Qualification{}, nil
	}
	doc, err := tx.Get(root.Collection(kind + "s").Doc(id))
	if status.Code(err) == codes.NotFound {
		return domain.Qualification{}, nil
	}
	if err != nil {
		return domain.Qualification{}, err
	}
	var resource struct {
		Mode     string `firestore:"membershipMode"`
		Disabled bool   `firestore:"disabled"`
	}
	if err := doc.DataTo(&resource); err != nil {
		return domain.Qualification{}, err
	}
	if resource.Mode != "membership" || resource.Disabled {
		return domain.Qualification{}, nil
	}
	return readQualification(tx, root, kind, id, actor)
}

func readQualification(tx *firestore.Transaction, root *firestore.DocumentRef, kind, id, actor string) (domain.Qualification, error) {
	m, err := readRelationship(tx, root, kind, id, actor)
	return m.Qualification, err
}

func relationshipRef(root *firestore.DocumentRef, kind, id, actor string) *firestore.DocumentRef {
	return root.Collection("memberships").Doc(firestorekey.Encode(kind, id, actor))
}

type relationshipRecord struct {
	Status           string `firestore:"status"`
	Role             string `firestore:"role"`
	Generation       int64  `firestore:"generation"`
	ParentKind       string `firestore:"parentKind"`
	ParentID         string `firestore:"parentId"`
	ParentGeneration int64  `firestore:"parentGeneration"`
	Version          int64  `firestore:"version"`
}

func readRelationship(tx *firestore.Transaction, root *firestore.DocumentRef, kind, id, actor string) (domain.TeamMembership, error) {
	if actor == "" || id == "" {
		return domain.TeamMembership{}, nil
	}
	doc, err := tx.Get(relationshipRef(root, kind, id, actor))
	if status.Code(err) == codes.NotFound {
		return domain.TeamMembership{}, nil
	}
	if err != nil {
		return domain.TeamMembership{}, err
	}
	var r relationshipRecord
	if err := doc.DataTo(&r); err != nil {
		return domain.TeamMembership{}, err
	}
	return domain.TeamMembership{Version: r.Version, Qualification: domain.Qualification{
		Status: r.Status, Role: r.Role, Generation: r.Generation,
		ParentKind: r.ParentKind, ParentID: r.ParentID, ParentGeneration: r.ParentGeneration,
	}}, nil
}

// TeamCandidates pages over the same ten relationship documents as the group
// catalog cursor. Candidate IDs still require a current Team qualification.
func TeamCandidates(tx *firestore.Transaction, root *firestore.DocumentRef, actor, after string) ([]string, string, error) {
	members := root.Collection("memberships")
	q := members.Where("userId", "==", actor).OrderBy(firestore.DocumentID, firestore.Asc)
	if after != "" {
		q = q.StartAfter(members.Doc(after))
	}
	docs, err := tx.Documents(q.Limit(11)).GetAll()
	if err != nil {
		return nil, "", err
	}
	var next string
	if len(docs) > 10 {
		next = docs[9].Ref.ID
		docs = docs[:10]
	}
	var ids []string
	for _, doc := range docs {
		var candidate struct {
			Kind string `firestore:"resourceType"`
			ID   string `firestore:"resourceId"`
		}
		if err := doc.DataTo(&candidate); err != nil {
			return nil, "", err
		}
		if candidate.Kind == "team" {
			ids = append(ids, candidate.ID)
		}
	}
	return ids, next, nil
}

// ParentIDs enumerates active canonical relationships. Resource consumers
// validate the lifecycle and membership mode before exposing a candidate.
func ParentIDs(tx *firestore.Transaction, root *firestore.DocumentRef, kind, user string) ([]string, error) {
	docs, err := tx.Documents(root.Collection("memberships").Where("userId", "==", user)).GetAll()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, doc := range docs {
		var row struct {
			Kind string `firestore:"resourceType"`
			ID   string `firestore:"resourceId"`
		}
		if err := doc.DataTo(&row); err != nil {
			return nil, err
		}
		if row.Kind != kind || len(row.ID) != 36 || uuid.Validate(row.ID) != nil || doc.Ref.ID != relationshipRef(root, kind, row.ID, user).ID {
			continue
		}
		var r relationshipRecord
		if err := doc.DataTo(&r); err != nil {
			return nil, err
		}
		if (domain.Qualification{Status: r.Status, Role: r.Role, Generation: r.Generation}).ActiveFor(kind) {
			ids = append(ids, row.ID)
		}
	}
	return ids, nil
}

func EnterpriseRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, user string) (string, error) {
	q, err := parentQualification(tx, root, "enterprise", id, user)
	if !q.ActiveFor("enterprise") {
		return "", err
	}
	return q.Role, err
}

func OpenOrganization(tx *firestore.Transaction, root *firestore.DocumentRef, id, owner string) error {
	if err := tx.Create(root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", id)), map[string]any{"ownerUserId": owner, "membershipOwnerVersion": 1}); err != nil {
		return err
	}
	return tx.Create(relationshipRef(root, "organization", id, owner), map[string]any{"resourceType": "organization", "resourceId": id, "userId": owner, "status": "active", "role": "member", "version": 1, "generation": 1})
}

func OpenEnterprise(tx *firestore.Transaction, root *firestore.DocumentRef, id, owner string) error {
	return tx.Create(relationshipRef(root, "enterprise", id, owner), map[string]any{"resourceType": "enterprise", "resourceId": id, "userId": owner, "status": "active", "role": "owner", "version": 1, "generation": 1})
}

func GrantEnterpriseOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id, user string) error {
	return WriteEnterpriseRole(tx, root, id, user, "owner")
}

// HasOtherEnterpriseOwner checks canonical active qualifications in this transaction.
func HasOtherEnterpriseOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id, except string) (bool, error) {
	docs, err := tx.Documents(root.Collection("memberships").Where("resourceId", "==", id)).GetAll()
	if err != nil {
		return false, err
	}
	for _, doc := range docs {
		var candidate struct {
			User string `firestore:"userId"`
			Kind string `firestore:"resourceType"`
		}
		if err := doc.DataTo(&candidate); err != nil {
			return false, err
		}
		if candidate.Kind != "enterprise" || candidate.User == "" || candidate.User == except || doc.Ref.ID != relationshipRef(root, "enterprise", id, candidate.User).ID {
			continue
		}
		var r relationshipRecord
		if err := doc.DataTo(&r); err != nil {
			return false, err
		}
		if r.Status == "active" && r.Role == "owner" && r.Generation > 0 {
			return true, nil
		}
	}
	return false, nil
}

func WriteEnterpriseRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, user, role string) error {
	if role != "owner" && role != "manager" && role != "member" && role != "removed" {
		return domain.ErrInvalidQualification
	}
	r, err := readRelationship(tx, root, "enterprise", id, user)
	if err != nil {
		return err
	}
	active := r.ActiveFor("enterprise")
	if active && r.Role == role {
		return nil
	}
	if r.Status != "" && !active && (r.Status != "removed" || r.Generation <= 0) {
		return domain.ErrInvalidQualification
	}
	status := "active"
	if role == "removed" {
		if !active {
			return nil
		}
		status, role = "removed", r.Role
	} else if !active {
		r.Generation++
	}
	return tx.Set(relationshipRef(root, "enterprise", id, user), map[string]any{"resourceType": "enterprise", "resourceId": id, "userId": user, "status": status, "role": role, "version": r.Version + 1, "generation": r.Generation}, firestore.MergeAll)
}
