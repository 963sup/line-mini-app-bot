package membershipdb

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"slices"

	"cloud.google.com/go/firestore"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/application"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s Store) ChangeTeamMember(ctx context.Context, cmd membershipapp.TeamMemberChange, decide func(membershipapp.TeamMemberFacts, bool) (membershipdomain.TeamMembership, error)) error {
	if !validTeamID(cmd.TeamID) {
		return membershipdomain.ErrInvalidQualification
	}
	root := s.DB.Collection("channels").Doc(s.Channel)
	return s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		facts, err := s.teamMemberFacts(tx, root, cmd)
		if err != nil {
			return err
		}
		receipt := root.Collection("membershipAudits").Doc(firestorekey.Encode("team_member_change", cmd.TeamID, cmd.ActorID, cmd.RequestID))
		fingerprint := firestorekey.JSONDigest(cmd)
		prior, err := tx.Get(receipt)
		replay := err == nil
		if err != nil && status.Code(err) != codes.NotFound {
			return err
		}
		// Authorize the current action before using a previous receipt.
		next, err := decide(facts, replay)
		if err != nil {
			return err
		}
		if replay {
			value, err := prior.DataAt("fingerprint")
			if err != nil {
				return err
			}
			if value != fingerprint {
				return membershipdomain.ErrQualificationConflict
			}
			return nil
		}
		if next != facts.Target {
			ref := relationshipRef(root, "team", cmd.TeamID, cmd.TargetID)
			record := teamMemberRecord(cmd.TeamID, cmd.TargetID, next)
			if err := tx.Set(ref, record, firestore.MergeAll); err != nil {
				return err
			}
		}
		return tx.Create(receipt, map[string]any{
			"resourceType": "team", "resourceId": cmd.TeamID, "actorUserId": cmd.ActorID, "targetUserId": cmd.TargetID,
			"requestId": cmd.RequestID, "fingerprint": fingerprint, "action": "team_member_change",
			"beforeVersion": facts.Target.Version, "afterVersion": next.Version, "role": next.Role, "status": next.Status,
			"at": firestore.ServerTimestamp,
		})
	})
}

func (s Store) teamMemberFacts(tx *firestore.Transaction, root *firestore.DocumentRef, cmd membershipapp.TeamMemberChange) (membershipapp.TeamMemberFacts, error) {
	var facts membershipapp.TeamMemberFacts
	if s.TeamParent == nil {
		return facts, errMissingReader
	}
	scope, parentID, active, err := s.TeamParent(tx, root, cmd.TeamID)
	if status.Code(err) == codes.NotFound || err == nil && !active {
		return facts, membership.ErrForbidden
	}
	if err != nil {
		return facts, err
	}
	parent, err := s.parentQualification(tx, root, scope, parentID, cmd.ActorID)
	if err != nil {
		return facts, err
	}
	if !parent.ActiveFor(scope) {
		return facts, membership.ErrForbidden
	}
	facts.ParentKind, facts.ParentID = scope, parentID
	facts.ParentManager, err = s.managesParent(tx, root, scope, parentID, cmd.ActorID, parent)
	if err != nil {
		return facts, err
	}
	actor, err := readQualification(tx, root, "team", cmd.TeamID, cmd.ActorID)
	if err != nil {
		return facts, err
	}
	facts.TeamMember = actor.ActiveFor("team") && actor.MatchesParent(scope, parentID, parent)
	facts.TeamMaintainer = actor.Role == "maintainer" && facts.TeamMember
	facts.Target, err = readRelationship(tx, root, "team", cmd.TeamID, cmd.TargetID)
	if err == nil && cmd.Role != "" {
		facts.TargetParent, err = s.parentQualification(tx, root, scope, parentID, cmd.TargetID)
	}
	return facts, err
}

// qualifiedParentManager reads the effective parent qualification and its management authority.
func (s Store) qualifiedParentManager(tx *firestore.Transaction, root *firestore.DocumentRef, kind, parentID, actor string) (membershipdomain.Qualification, error) {
	parent, err := s.parentQualification(tx, root, kind, parentID, actor)
	if err != nil {
		return parent, err
	}
	allowed, err := s.managesParent(tx, root, kind, parentID, actor, parent)
	if err == nil && !allowed {
		err = membership.ErrForbidden
	}
	return parent, err
}

func (s Store) RequireTeamParentManager(tx *firestore.Transaction, root *firestore.DocumentRef, kind, parentID, actor string) error {
	_, err := s.qualifiedParentManager(tx, root, kind, parentID, actor)
	return err
}

// OpenTeamMembership grants the initial maintainer in the Team creation transaction.
func (s Store) OpenTeamMembership(tx *firestore.Transaction, root *firestore.DocumentRef, teamID, kind, parentID, actor, maintainer string) error {
	parent, err := s.qualifiedParentManager(tx, root, kind, parentID, actor)
	if err != nil {
		return err
	}
	target := parent
	if maintainer != actor {
		target, err = s.parentQualification(tx, root, kind, parentID, maintainer)
		if err != nil {
			return err
		}
	}
	if !target.ActiveFor(kind) {
		return membership.ErrForbidden
	}
	next, err := (membershipdomain.TeamMembership{}).Grant("maintainer", kind, parentID, target, 0)
	if err != nil {
		return err
	}
	if err := tx.Create(relationshipRef(root, "team", teamID, maintainer), teamMemberRecord(teamID, maintainer, next)); err != nil {
		return err
	}
	return tx.Create(root.Collection("membershipAudits").Doc(firestorekey.Encode("team_opened", teamID)), map[string]any{
		"resourceType": "team", "resourceId": teamID, "actorUserId": actor,
		"targetUserId": maintainer, "action": "team_opened", "at": firestore.ServerTimestamp,
	})
}

func (s Store) managesParent(tx *firestore.Transaction, root *firestore.DocumentRef, kind, parentID, actor string, parent membershipdomain.Qualification) (bool, error) {
	if !parent.ActiveFor(kind) {
		return false, nil
	}
	if kind == "enterprise" {
		return parent.Role == "owner" || parent.Role == "manager", nil
	}
	if kind != "organization" {
		return false, nil
	}
	record, err := (work{store: s, tx: tx, root: root}).readOrganization(parentID)
	if errors.Is(err, membership.ErrForbidden) {
		return false, nil
	}
	return slices.Contains(record.Owners, actor) && err == nil, err
}

func teamMemberRecord(teamID, user string, next membershipdomain.TeamMembership) map[string]any {
	return map[string]any{
		"resourceType": "team", "resourceId": teamID, "userId": user,
		"status": next.Status, "role": next.Role, "generation": next.Generation, "version": next.Version,
		"parentKind": next.ParentKind, "parentId": next.ParentID, "parentGeneration": next.ParentGeneration,
		"updatedAt": firestore.ServerTimestamp,
	}
}

func (s Store) TeamRoster(ctx context.Context, team, actor string) (membershipapp.TeamRoster, error) {
	var roster membershipapp.TeamRoster
	if !validTeamID(team) {
		return roster, membershipdomain.ErrInvalidQualification
	}
	root := s.DB.Collection("channels").Doc(s.Channel)
	err := s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		facts, err := s.teamMemberFacts(tx, root, membershipapp.TeamMemberChange{TeamID: team, ActorID: actor})
		if err != nil {
			return err
		}
		if !facts.ParentManager && !facts.TeamMember {
			return membership.ErrForbidden
		}
		docs, err := tx.Documents(root.Collection("memberships").Where("resourceId", "==", team)).GetAll()
		if err != nil {
			return err
		}
		roster = membershipapp.TeamRoster{CanManageMembers: facts.ParentManager || facts.TeamMaintainer, CanManageMaintainers: facts.ParentManager, Members: make([]membershipapp.TeamPerson, 0, len(docs))}
		for _, doc := range docs {
			data := doc.Data()
			if data["resourceType"] != "team" {
				continue
			}
			user, ok := data["userId"].(string)
			if !ok || user == "" || doc.Ref.ID != relationshipRef(root, "team", team, user).ID {
				continue
			}
			var record relationshipRecord
			if err := doc.DataTo(&record); err != nil {
				return err
			}
			relationship := record.membership()
			active := false
			if relationship.ActiveFor("team") {
				parent, err := s.parentQualification(tx, root, facts.ParentKind, facts.ParentID, user)
				if err != nil {
					return err
				}
				active = relationship.MatchesParent(facts.ParentKind, facts.ParentID, parent)
			}
			memberID := membership.MemberRef(team, user)
			if !roster.CanManageMembers {
				if !active {
					continue
				}
				user = ""
			}
			roster.Members = append(roster.Members, membershipapp.TeamPerson{MemberID: memberID, UserID: user, Role: record.Role, Active: active, Version: record.Version})
		}
		return nil
	})
	return roster, err
}
