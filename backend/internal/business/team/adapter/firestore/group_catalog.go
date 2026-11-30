package teamdb

import (
	"context"
	"encoding/base64"
	organizationDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	"strings"

	"cloud.google.com/go/firestore"
	groupdto "github.com/963sup/line-mini-app-bot/internal/business/team/application/dto"
	groupport "github.com/963sup/line-mini-app-bot/internal/business/team/application/port"
	groupentity "github.com/963sup/line-mini-app-bot/internal/business/team/domain/entity"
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

func (s GroupCatalog) Get(ctx context.Context, actor, id string) (groupentity.Group, error) {
	if actor == "" || !lineid.ValidGroup(id) {
		return groupentity.Group{}, groupentity.ErrNotFound
	}
	result, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, organizationDomainEntity.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*groupentity.Group, error) {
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
	})
	if err != nil {
		return groupentity.Group{}, err
	}
	if result == nil {
		return groupentity.Group{}, groupentity.ErrNotFound
	}
	return *result, nil
}

func (s GroupCatalog) readGroup(tx *firestore.Transaction, root *firestore.DocumentRef, actor, id, groupID string) (*groupentity.Group, error) {
	if s.TeamMember == nil {
		return nil, groupport.ErrUnavailable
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
	return &groupentity.Group{
		ID: team.GroupID, GroupID: team.GroupID, Name: team.Name, Status: team.Status,
		Version: snap.UpdateTime.UnixMicro(), CreatedAt: snap.CreateTime, UpdatedAt: snap.UpdateTime,
	}, nil
}

func (s GroupCatalog) List(ctx context.Context, actor, cursor string) (groupdto.Page, error) {
	if actor == "" {
		return groupdto.Page{}, groupentity.ErrNotFound
	}
	scope := firestorekey.JSONDigest([]string{"teamMemberships", s.Channel, actor})
	var after string
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		prefix, id, ok := strings.Cut(string(raw), ":")
		if len(cursor) > 1024 || err != nil || !ok || prefix != scope || id == "" || strings.Contains(id, "/") {
			return groupdto.Page{}, groupport.ErrCursor
		}
		after = id
	}
	result, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, organizationDomainEntity.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*groupdto.Page, error) {
		page := &groupdto.Page{Items: []groupentity.Group{}}
		if s.Candidates == nil {
			return nil, groupport.ErrUnavailable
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
		return groupdto.Page{}, err
	}
	return *result, nil
}
