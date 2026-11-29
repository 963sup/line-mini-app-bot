// Package membershipfixture builds isolated Organization qualifications for integration tests.
package membershipfixture

import (
	"context"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

func Organization(ctx context.Context, org *firestore.DocumentRef, owner string, members ...string) (*firestore.WriteResult, error) {
	result, err := org.Set(ctx, map[string]any{"name": "Test organization", "createdBy": owner})
	if err != nil {
		return nil, err
	}
	root := org.Parent.Parent
	if _, err = root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", org.ID)).Set(ctx, map[string]any{"ownerUserId": owner, "membershipOwnerVersion": 1}); err != nil {
		return nil, err
	}
	for _, member := range append([]string{owner}, members...) {
		if _, err = SetActive(ctx, org, member, true); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func SetActive(ctx context.Context, org *firestore.DocumentRef, user string, active bool) (*firestore.WriteResult, error) {
	ref := org.Parent.Parent.Collection("memberships").Doc(firestorekey.Encode("organization", org.ID, user))
	if !active {
		return ref.Update(ctx, []firestore.Update{{Path: "status", Value: "removed"}, {Path: "version", Value: firestore.Increment(1)}})
	}
	return ref.Set(ctx, map[string]any{"resourceType": "organization", "resourceId": org.ID, "userId": user, "status": "active", "role": "member", "generation": firestore.Increment(1), "version": firestore.Increment(1)}, firestore.MergeAll)
}
