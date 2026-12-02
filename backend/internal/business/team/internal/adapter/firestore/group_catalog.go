package teamdb

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain"

	"cloud.google.com/go/firestore"
	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/dto"
	teamport "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/port"
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/entity"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GroupCatalog serves the existing group HTTP contract from formal Team data.
type GroupCatalog struct {
	Store
	Candidates func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, string, error)
}

func (s GroupCatalog) Get(ctx context.Context, actor, id string) (teamentity.Group, error) {
	if actor == "" || !lineid.ValidGroup(id) {
		return teamentity.Group{}, teamentity.ErrNotFound
	}
	result, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*teamentity.Group, error) {
		return s.groupByRoom(tx, root, actor, id)
	})
	if err != nil {
		return teamentity.Group{}, err
	}
	if result == nil {
		return teamentity.Group{}, teamentity.ErrNotFound
	}
	return *result, nil
}

// VisibleGroup reports room visibility without exposing the Team projection.
func (s GroupCatalog) VisibleGroup(ctx context.Context, actor, id string) (bool, error) {
	_, err := s.Get(ctx, actor, id)
	if errors.Is(err, teamentity.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// VisibleGroupIDs returns the room IDs and cursor from one authorized catalog page.
func (s GroupCatalog) VisibleGroupIDs(ctx context.Context, actor, cursor string) ([]string, string, error) {
	page, err := s.List(ctx, actor, cursor)
	if err != nil {
		return nil, "", err
	}
	ids := make([]string, 0, len(page.Items))
	for _, group := range page.Items {
		ids = append(ids, group.ID)
	}
	return ids, page.NextCursor, nil
}

// AllowsGroup checks the current room binding and formal membership in the caller's snapshot.
func (s GroupCatalog) AllowsGroup(tx *firestore.Transaction, root *firestore.DocumentRef, actor, id string) (bool, error) {
	if actor == "" || !lineid.ValidGroup(id) || root.Path != s.DB.Collection("channels").Doc(s.Channel).Path {
		return false, nil
	}
	group, err := s.groupByRoom(tx, root, actor, id)
	return group != nil, err
}

func (s GroupCatalog) groupByRoom(tx *firestore.Transaction, root *firestore.DocumentRef, actor, id string) (*teamentity.Group, error) {
	room, err := firestoretx.Read[roomDocument](tx, root.Collection("teamLineGroups").Doc(id))
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !validTeamID(room.TeamID) || room.LineDisconnected {
		return nil, nil
	}
	return s.readGroup(tx, root, actor, room.TeamID, id)
}

func (s GroupCatalog) readGroup(tx *firestore.Transaction, root *firestore.DocumentRef, actor, id, groupID string) (*teamentity.Group, error) {
	if s.TeamMember == nil {
		return nil, teamport.ErrUnavailable
	}
	snap, err := tx.Get(root.Collection("teams").Doc(id))
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var team teamDocument
	if err := snap.DataTo(&team); err != nil {
		return nil, err
	}
	if !lineid.ValidGroup(team.GroupID) || groupID != "" && team.GroupID != groupID {
		return nil, nil
	}
	if groupID == "" {
		room, err := firestoretx.Read[roomDocument](tx, root.Collection("teamLineGroups").Doc(team.GroupID))
		if status.Code(err) == codes.NotFound {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if room.LineDisconnected || room.TeamID != id {
			return nil, nil
		}
	}
	if team.Disabled || team.Status != "ACTIVE" {
		return nil, nil
	}
	ok, err := s.TeamMember(tx, root, id, team.Scope, team.Manager, actor)
	if err != nil || !ok {
		return nil, err
	}
	return &teamentity.Group{
		ID: team.GroupID, GroupID: team.GroupID, Name: team.Name, Status: team.Status,
		Version: snap.UpdateTime.UnixMicro(), CreatedAt: snap.CreateTime, UpdatedAt: snap.UpdateTime,
	}, nil
}

func (s GroupCatalog) List(ctx context.Context, actor, cursor string) (teamdto.Page, error) {
	if actor == "" {
		return teamdto.Page{}, teamentity.ErrNotFound
	}
	scope := firestorekey.JSONDigest([]string{"teamMemberships", s.Channel, actor})
	var after string
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		prefix, id, ok := strings.Cut(string(raw), ":")
		if len(cursor) > 1024 || err != nil || !ok || prefix != scope || id == "" || strings.Contains(id, "/") {
			return teamdto.Page{}, teamport.ErrCursor
		}
		after = id
	}
	result, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, teamdomain.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*teamdto.Page, error) {
		page := &teamdto.Page{Items: []teamentity.Group{}}
		if s.Candidates == nil {
			return nil, teamport.ErrUnavailable
		}
		ids, next, err := s.Candidates(tx, root, actor, after)
		if err != nil {
			return nil, err
		}
		if next != "" {
			page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(scope + ":" + next))
		}
		for _, id := range ids {
			if !validTeamID(id) {
				continue
			}
			group, err := s.readGroup(tx, root, actor, id, "")
			if err != nil {
				return nil, err
			}
			if group != nil {
				page.Items = append(page.Items, *group)
			}
		}
		return page, nil
	})
	if err != nil {
		return teamdto.Page{}, err
	}
	return *result, nil
}
