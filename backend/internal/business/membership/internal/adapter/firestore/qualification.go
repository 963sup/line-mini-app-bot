package membershipdb

import (
	"cloud.google.com/go/firestore"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// OrganizationMember checks current membership and organization lifecycle in the caller's transaction.
func (s Store) OrganizationMember(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID, actor string) (bool, error) {
	q, err := s.parentQualification(tx, root, "organization", organizationID, actor)
	return q.ActiveFor("organization"), err
}

// TeamMember checks the team relationship and the exact generation of the
// qualification from which it derives. Team supplies the management scope
// from the same transaction.
func (s Store) TeamMember(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, parentKind, parentID, actor string) (bool, error) {
	role, err := s.TeamRole(tx, root, teamID, parentKind, parentID, actor)
	return role != "", err
}

// TeamRole returns the role backed by the current parent qualification.
func (s Store) TeamRole(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, parentKind, parentID, actor string) (string, error) {
	q, err := s.teamQualification(tx, root, teamID, parentKind, parentID, actor)
	return q.Role, err
}

func (s Store) TeamGeneration(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, org, actor string) (int64, error) {
	q, err := s.teamQualification(tx, root, teamID, "organization", org, actor)
	return q.Generation, err
}

func (s Store) teamQualification(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, parentKind, parentID, actor string) (membershipdomain.Qualification, error) {
	if !validTeamID(teamID) {
		return membershipdomain.Qualification{}, nil
	}
	q, err := readQualification(tx, root, "team", teamID, actor)
	if err != nil || !q.ActiveFor("team") || q.ParentKind != parentKind || q.ParentID != parentID {
		return membershipdomain.Qualification{}, err
	}
	p, err := s.parentQualification(tx, root, parentKind, parentID, actor)
	if err != nil || !q.MatchesParent(parentKind, parentID, p) {
		return membershipdomain.Qualification{}, err
	}
	return q, nil
}

func (s Store) parentQualification(tx *firestore.Transaction, root *firestore.DocumentRef, kind, id, actor string) (membershipdomain.Qualification, error) {
	if (kind != "organization" && kind != "enterprise") || len(id) != 36 || uuid.Validate(id) != nil {
		return membershipdomain.Qualification{}, nil
	}
	var disabled bool
	var err error
	if kind == "organization" {
		if s.OrganizationScope == nil {
			return membershipdomain.Qualification{}, errMissingReader
		}
		_, disabled, err = s.OrganizationScope(tx, root, id)
	} else {
		if s.EnterpriseScope == nil {
			return membershipdomain.Qualification{}, errMissingReader
		}
		disabled, err = s.EnterpriseScope(tx, root, id)
	}
	if status.Code(err) == codes.NotFound {
		return membershipdomain.Qualification{}, nil
	}
	if err != nil {
		return membershipdomain.Qualification{}, err
	}
	if disabled {
		return membershipdomain.Qualification{}, nil
	}
	return readQualification(tx, root, kind, id, actor)
}

func readQualification(tx *firestore.Transaction, root *firestore.DocumentRef, kind, id, actor string) (membershipdomain.Qualification, error) {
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

func readRelationship(tx *firestore.Transaction, root *firestore.DocumentRef, kind, id, actor string) (membershipdomain.TeamMembership, error) {
	if actor == "" || id == "" {
		return membershipdomain.TeamMembership{}, nil
	}
	doc, err := tx.Get(relationshipRef(root, kind, id, actor))
	if status.Code(err) == codes.NotFound {
		return membershipdomain.TeamMembership{}, nil
	}
	if err != nil {
		return membershipdomain.TeamMembership{}, err
	}
	var r relationshipRecord
	if err := doc.DataTo(&r); err != nil {
		return membershipdomain.TeamMembership{}, err
	}
	return r.membership(), nil
}

func (r relationshipRecord) membership() membershipdomain.TeamMembership {
	return membershipdomain.TeamMembership{Version: r.Version, Qualification: membershipdomain.Qualification{
		Status: r.Status, Role: r.Role, Generation: r.Generation,
		ParentKind: r.ParentKind, ParentID: r.ParentID, ParentGeneration: r.ParentGeneration,
	}}
}

func validTeamID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil && parsed.String() == id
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
		if candidate.Kind == "team" && validTeamID(candidate.ID) && doc.Ref.ID == relationshipRef(root, "team", candidate.ID, actor).ID {
			ids = append(ids, candidate.ID)
		}
	}
	return ids, next, nil
}

// ParentIDs enumerates active canonical relationships. Resource consumers
// validate the resource lifecycle before exposing a candidate.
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
		if (membershipdomain.Qualification{Status: r.Status, Role: r.Role, Generation: r.Generation}).ActiveFor(kind) {
			ids = append(ids, row.ID)
		}
	}
	return ids, nil
}

func (s Store) EnterpriseRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, user string) (string, error) {
	q, err := s.parentQualification(tx, root, "enterprise", id, user)
	if !q.ActiveFor("enterprise") {
		return "", err
	}
	return q.Role, err
}

func OpenOrganization(tx *firestore.Transaction, root *firestore.DocumentRef, id, owner string) error {
	resource, err := membershipdomain.NewResourceRef(root.ID, "organization", id)
	if err != nil {
		return err
	}
	opening, err := membershipdomain.OpenScope(resource, owner)
	if err != nil {
		return err
	}
	id, owner = opening.Resource().ID(), opening.OwnerID()
	return tx.Create(relationshipRef(root, "organization", id, owner), map[string]any{"resourceType": "organization", "resourceId": id, "userId": owner, "status": "active", "role": "member", "version": 1, "generation": 1})
}

func OpenEnterprise(tx *firestore.Transaction, root *firestore.DocumentRef, id, owner string) error {
	return tx.Create(relationshipRef(root, "enterprise", id, owner), map[string]any{"resourceType": "enterprise", "resourceId": id, "userId": owner, "status": "active", "role": "owner", "version": 1, "generation": 1})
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
		return membershipdomain.ErrInvalidQualification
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
		return membershipdomain.ErrInvalidQualification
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
