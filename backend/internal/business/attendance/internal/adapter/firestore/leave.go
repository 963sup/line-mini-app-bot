package firestore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"cloud.google.com/go/firestore"
	attendanceport "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/port"
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	attendancepolicy "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/policy"
	attendancevalueobject "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/valueobject"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type leaveDocument struct {
	ID        string    `firestore:"id,omitempty"`
	GroupID   string    `firestore:"groupID"`
	LaunchKey string    `firestore:"launchKey"`
	Kind      string    `firestore:"kind"`
	Start     time.Time `firestore:"start"`
	End       time.Time `firestore:"end"`
	Reason    string    `firestore:"reason"`
	CreatedAt time.Time `firestore:"createdAt"`
}

func (d leaveDocument) domain(id string) attendanceentity.Leave {
	if d.ID != "" {
		id = d.ID
	}
	return attendanceentity.Leave{ID: id, GroupID: d.GroupID, Kind: d.Kind, Start: d.Start, End: d.End, Reason: d.Reason, CreatedAt: d.CreatedAt}
}

func (s *Attendance) leaveLaunches() *firestore.CollectionRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("leaveLaunches")
}

func (s *Attendance) CreateLeaveLaunch(ctx context.Context, group string) (_ string, err error) {
	defer func() { err = translateError(err, nil) }()
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw[:])
	_, err = s.leaveLaunches().Doc(firestorekey.Encode(token)).Create(ctx, launch{GroupID: group, ExpiresAt: time.Now().UTC().Add(30 * time.Minute)})
	return token, err
}

func (s *Attendance) LeaveGroup(ctx context.Context, launchToken string) (_ string, err error) {
	defer func() { err = translateError(err, nil) }()
	snap, err := s.leaveLaunches().Doc(firestorekey.Encode(launchToken)).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return "", attendanceport.ErrExpiredLaunch
	}
	if err != nil {
		return "", err
	}
	var l launch
	if err = snap.DataTo(&l); err != nil {
		return "", err
	}
	if !time.Now().Before(l.ExpiresAt) {
		return "", attendanceport.ErrExpiredLaunch
	}
	return l.GroupID, nil
}

func (s *Attendance) SubmitLeave(ctx context.Context, launchToken, userID, requestKey string, proposal attendanceentity.Leave) (_ attendanceentity.Leave, err error) {
	defer func() { err = translateError(err, nil) }()
	if !attendancevalueobject.ValidLeaveKey(requestKey) || userID == "" || proposal.GroupID == "" {
		return attendanceentity.Leave{}, attendanceentity.ErrInvalidLeave
	}
	proposal, err = attendancepolicy.NormalizeLeave(proposal)
	if err != nil {
		return attendanceentity.Leave{}, err
	}
	ref := s.user(userID).Collection("leaveRequests").Doc(firestorekey.Encode(requestKey))
	var result attendanceentity.Leave
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(s.leaveLaunches().Doc(firestorekey.Encode(launchToken)))
		if status.Code(err) == codes.NotFound {
			return attendanceport.ErrExpiredLaunch
		}
		if err != nil {
			return err
		}
		var l launch
		if err = snap.DataTo(&l); err != nil {
			return err
		}
		if !time.Now().Before(l.ExpiresAt) || l.GroupID != proposal.GroupID {
			return attendanceport.ErrExpiredLaunch
		}
		snap, err = tx.Get(ref)
		if err == nil {
			var old leaveDocument
			if err = snap.DataTo(&old); err != nil {
				return err
			}
			if old.LaunchKey != firestorekey.Encode(launchToken) || old.GroupID != proposal.GroupID || old.Kind != proposal.Kind || !old.Start.Equal(proposal.Start) || !old.End.Equal(proposal.End) || old.Reason != proposal.Reason {
				return attendanceentity.ErrLeaveConflict
			}
			result = old.domain(ref.ID)
			return nil
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		id, err := uuid.NewRandom()
		if err != nil {
			return err
		}
		d := leaveDocument{ID: id.String(), GroupID: l.GroupID, LaunchKey: firestorekey.Encode(launchToken), Kind: proposal.Kind, Start: proposal.Start, End: proposal.End, Reason: proposal.Reason, CreatedAt: time.Now().UTC()}
		result = d.domain(ref.ID)
		return tx.Create(ref, d)
	})
	return result, err
}

func (s *Attendance) RecentLeaves(ctx context.Context, user string) (_ []attendanceentity.Leave, err error) {
	defer func() { err = translateError(err, nil) }()
	snaps, err := s.user(user).Collection("leaveRequests").OrderBy("createdAt", firestore.Desc).Limit(20).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	result := make([]attendanceentity.Leave, 0, len(snaps))
	for _, snap := range snaps {
		var d leaveDocument
		if err := snap.DataTo(&d); err != nil {
			return nil, err
		}
		result = append(result, d.domain(snap.Ref.ID))
	}
	return result, nil
}

var _ attendanceport.LeaveStore = (*Attendance)(nil)
