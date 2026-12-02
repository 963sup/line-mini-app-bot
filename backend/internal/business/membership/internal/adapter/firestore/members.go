package membershipdb

import (
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"time"

	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"

	"cloud.google.com/go/firestore"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/application"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (w work) Roster(id string) (membershipapp.Roster, error) {
	record, err := w.readOrganization(id)
	if err != nil {
		return membershipapp.Roster{}, err
	}
	users, err := OrganizationRoster(w.tx, w.root, id)
	return membershipapp.Roster{Name: record.Name, Owners: record.Owners, UserIDs: users}, err
}

func (w work) departureReceipt(org, actor, request string) *firestore.DocumentRef {
	return w.root.Collection("membershipAudits").Doc(firestorekey.Encode("departure", org, actor, request))
}

func (w work) Departure(org, actor, request string) (membershipapp.Departure, bool, error) {
	snap, err := w.tx.Get(w.departureReceipt(org, actor, request))
	if status.Code(err) == codes.NotFound {
		return membershipapp.Departure{}, false, nil
	}
	if err != nil {
		return membershipapp.Departure{}, false, err
	}
	var record struct {
		TargetRef string `firestore:"targetRef"`
	}
	err = snap.DataTo(&record)
	return membershipapp.Departure{TargetRef: record.TargetRef}, true, err
}

func (w work) departureMarker(org, actor string) *firestore.DocumentRef {
	return w.organization(org).Collection("membershipDepartures").Doc(firestorekey.Encode(actor))
}

func (w work) LastDeparture(org, actor string) (time.Time, error) {
	snap, err := w.tx.Get(w.departureMarker(org, actor))
	if status.Code(err) == codes.NotFound {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	var record struct {
		At time.Time `firestore:"at"`
	}
	err = snap.DataTo(&record)
	return record.At, err
}

func (w work) SaveDeparture(org, target string, d membershipapp.Departure) error {
	relationship, err := readRelationship(w.tx, w.root, "organization", org, target)
	if err != nil {
		return err
	}
	if w.store.RemoveOwner != nil {
		if err := w.store.RemoveOwner(w.tx, w.root, org, d.ActorID, target); err != nil {
			return err
		}
	}
	if err := w.writeOrganizationMember(org, target, false, relationship); err != nil {
		return err
	}
	if err := w.tx.Set(w.departureMarker(org, target), map[string]any{"at": d.At}); err != nil {
		return err
	}
	return w.tx.Create(w.departureReceipt(org, d.ActorID, d.RequestID), map[string]any{
		"resourceType": "organization", "resourceId": org, "actorUserId": d.ActorID,
		"targetUserId": target, "targetRef": d.TargetRef, "requestId": d.RequestID,
		"at": d.At, "action": "end_membership",
	})
}

// OrganizationRoster returns active, canonically keyed Organization relationships.
// The caller checks the resource lifecycle in the same transaction.
func OrganizationRoster(tx *firestore.Transaction, root *firestore.DocumentRef, id string) ([]string, error) {
	docs, err := tx.Documents(root.Collection("memberships").Where("resourceId", "==", id)).GetAll()
	if err != nil {
		return nil, err
	}
	var users []string
	for _, doc := range docs {
		var candidate struct {
			User string `firestore:"userId"`
			Kind string `firestore:"resourceType"`
		}
		if err := doc.DataTo(&candidate); err != nil {
			return nil, err
		}
		if candidate.Kind != "organization" || candidate.User == "" || doc.Ref.ID != relationshipRef(root, "organization", id, candidate.User).ID {
			continue
		}
		var r membershipdomain.TeamMembership
		if err := doc.DataTo(&r); err != nil {
			return nil, err
		}
		q := membershipdomain.Qualification{Status: r.Status, Role: r.Role, Generation: r.Generation}
		if q.ActiveFor("organization") {
			users = append(users, candidate.User)
		}
	}
	return users, nil
}

func (w work) changeOrganizationMember(id, user string, grant bool) error {
	r, err := readRelationship(w.tx, w.root, "organization", id, user)
	if err != nil {
		return err
	}
	return w.writeOrganizationMember(id, user, grant, r)
}

func (w work) writeOrganizationMember(id, user string, grant bool, r membershipdomain.TeamMembership) error {
	if r.Generation < 0 || r.Version < 0 || (r.Status != "" && (r.Role != "member" || r.Generation <= 0 || (r.Status != "active" && r.Status != "removed"))) {
		return membership.ErrForbidden
	}
	status := "removed"
	if grant {
		status = "active"
		r.Generation++
	}
	return w.tx.Set(relationshipRef(w.root, "organization", id, user), map[string]any{
		"resourceType": "organization", "resourceId": id, "userId": user, "role": "member", "status": status, "generation": r.Generation, "version": r.Version + 1,
	}, firestore.MergeAll)
}
