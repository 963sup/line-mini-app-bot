package application

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"slices"
	"strings"
	"time"
)

var (
	ErrLastActiveOwner   = errors.New("the last active owner must remain")
	ErrDepartureConflict = errors.New("departure request conflicts with an earlier request")
)

type Roster struct {
	Name            string
	Owners, UserIDs []string
}

type Member struct {
	ID                     string
	Owner, Self, CanRemove bool
}

type Members struct {
	Name                         string
	People                       []Member
	CanLeave, CanRemove, IsOwner bool
}

type Departure struct {
	ActorID, RequestID, TargetRef string
	At                            time.Time
}

func (s Service) ListMembers(ctx context.Context, actor, organization string) (Members, error) {
	var result Members
	err := s.Store.Run(ctx, func(w Work) error {
		roster, err := w.Roster(organization)
		if err != nil {
			return err
		}
		owner := slices.Contains(roster.Owners, actor)
		if !slices.Contains(roster.UserIDs, actor) {
			return membership.ErrForbidden
		}
		result = Members{Name: roster.Name, CanLeave: !owner || len(roster.Owners) > 1, CanRemove: owner, IsOwner: owner}
		seen := map[string]bool{}
		for _, user := range roster.UserIDs {
			if user == "" || seen[user] {
				continue
			}
			seen[user] = true
			isOwner := slices.Contains(roster.Owners, user)
			result.People = append(result.People, Member{ID: membership.MemberRef(organization, user), Owner: isOwner, Self: user == actor, CanRemove: owner && !isOwner})
		}
		return nil
	})
	return result, err
}

func (s Service) EndMembership(ctx context.Context, actor, organization, targetRef, requestID string) error {
	if actor == "" || requestID == "" || len(requestID) > 128 || strings.TrimSpace(requestID) != requestID {
		return ErrDepartureConflict
	}
	return s.Store.Run(ctx, func(w Work) error {
		roster, err := w.Roster(organization)
		if err != nil {
			return err
		}
		if targetRef != "" && !slices.Contains(roster.Owners, actor) {
			return membership.ErrForbidden
		}
		prior, exists, err := w.Departure(organization, actor, requestID)
		if err != nil {
			return err
		}
		if exists {
			if prior.TargetRef != targetRef {
				return ErrDepartureConflict
			}
			return nil
		}
		target := actor
		if targetRef == "" {
			if len(roster.Owners) < 2 && slices.Contains(roster.Owners, actor) {
				return ErrLastActiveOwner
			}
			if !slices.Contains(roster.UserIDs, actor) {
				return membership.ErrForbidden
			}
		} else {
			target = ""
			for _, user := range roster.UserIDs {
				if user != "" && membership.MemberRef(organization, user) == targetRef {
					target = user
					break
				}
			}
			if target == "" {
				return membership.ErrForbidden
			}
			if slices.Contains(roster.Owners, target) {
				return ErrLastActiveOwner
			}
		}
		return w.SaveDeparture(organization, target, Departure{actor, requestID, targetRef, time.Now()})
	})
}
