package firestore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	attendancedto "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/dto"
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	attendancevalueobject "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/valueobject"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCorrectionReceiptHashNormalizesEquivalentRequests(t *testing.T) {
	start := time.Date(2026, 11, 1, 8, 0, 0, 0, time.FixedZone("Taipei", 8*3600))
	original := attendanceentity.Correction{GroupID: "g", RecordID: "r", Reason: "clock", Start: start, End: start.Add(time.Hour)}
	hash, err := correctionPayloadHash(original)
	if err != nil {
		t.Fatal(err)
	}
	retry := original
	retry.ID, retry.UserKey, retry.CreatedAt = "assigned", "user", start
	retry.Start, retry.End = retry.Start.UTC(), retry.End.UTC()
	retry.Breaks = []attendancevalueobject.Interval{}
	got, err := correctionPayloadHash(retry)
	if err != nil || got != hash {
		t.Fatalf("equivalent retry changed hash: %v", err)
	}
	retry.Reason = "different reason"
	got, err = correctionPayloadHash(retry)
	if err != nil || got == hash {
		t.Fatalf("changed request reused hash: %v", err)
	}
}

func TestTechnicalErrorsPassThroughStorage(t *testing.T) {
	raw := status.Error(codes.NotFound, "private document details")
	if !errors.Is(translateError(raw, attendanceentity.ErrCorrection), attendanceentity.ErrCorrection) {
		t.Fatal("missing correction not translated")
	}
	got := translateError(raw, nil)
	if got != raw {
		t.Fatal("technical error was replaced")
	}
	if translateError(status.Error(codes.DeadlineExceeded, "timeout"), nil) != context.DeadlineExceeded {
		t.Fatal("gRPC timeout was not translated")
	}
	if translateError(status.Error(codes.Canceled, "canceled"), nil) != context.Canceled {
		t.Fatal("gRPC cancellation was not translated")
	}
	if translateError(context.Canceled, nil) != context.Canceled {
		t.Fatal("context cancellation lost")
	}
}

func TestFirestoreDocumentRoundTripsAndReceiptReplay(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires local Firestore emulator")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "boundary-local-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	now := time.Date(2026, 11, 1, 8, 0, 0, 123000000, time.UTC)
	record := attendanceentity.Record{RecordID: "r1", GroupID: "g", ClockInAt: now, IsOpen: true, ClockInPosition: &attendancevalueobject.Position{Latitude: 25.1234567890123, Longitude: 121.9876543210123, CapturedAt: now, AccuracyMeters: 1}, Breaks: []attendancevalueobject.Interval{{Start: now, End: now.Add(time.Minute)}}, SourceEventIDs: []string{"event"}, SchemaVersion: 3}
	correction := attendanceentity.Correction{ID: "c1", UserKey: firestorekey.Encode("u"), GroupID: "g", RecordID: "r1", Start: now, End: now.Add(time.Hour), Reason: "reason", RestConfirmed: true, CreatedAt: now}
	request := requestDocument{GroupID: "g", UserID: firestorekey.Encode("u"), EventID: "e", Action: "clock-in", EventTime: now.UnixMilli(), ExpiresAt: now.Add(time.Hour)}
	cases := []struct {
		name     string
		document any
	}{
		{"record", recordDocumentFrom(record)},
		{"result", resultDocumentFrom(attendancedto.PunchResult{Code: "clocked_in", Record: record})},
		{"request", request},
		{"correction", correctionDocumentFrom(correction)},
	}

	root := client.Collection("codecBoundary").Doc(fmt.Sprint(time.Now().UnixNano())).Collection("documents")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ref := root.Doc(tc.name)
			if _, err := ref.Set(ctx, tc.document); err != nil {
				t.Fatal(err)
			}
			snap, err := ref.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			switch tc.name {
			case "request":
				var got requestDocument
				if err := snap.DataTo(&got); err != nil || !reflect.DeepEqual(got, request) {
					t.Fatalf("request round trip: %+v, %v", got, err)
				}
			case "record":
				var got attendanceentity.Record
				if err := decodeRecord(snap, &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, record) {
					t.Fatalf("record round trip: %#v", got)
				}
			case "result":
				var got attendancedto.PunchResult
				if err := decodeResult(snap, &got); err != nil || got.Record.RecordID != "r1" {
					t.Fatal("result round trip failed", err)
				}
			case "correction":
				var got attendanceentity.Correction
				if err := decodeCorrection(snap, &got); err != nil || !reflect.DeepEqual(got, correction) {
					t.Fatal("correction round trip failed", err)
				}
			}
		})
	}
	// A saved receipt replays without reading a revised or deleted shift.
	store := &Attendance{Client: client, ChannelID: fmt.Sprint("receipt-replay-", time.Now().UnixNano())}
	key := "00000000-0000-4000-8000-000000000001"
	expected := firestorekey.Encode("correction", "u", key)
	hash, err := correctionPayloadHash(correction)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.user("u").Collection("attendanceCorrectionReceipts").Doc(firestorekey.Encode(key)).Set(ctx, correctionReceipt{Version: 1, PayloadHash: hash, CorrectionID: expected})
	if err != nil {
		t.Fatal(err)
	}
	id, err := store.ProposeCorrectionOnce(ctx, "u", key, correction, now)
	if err != nil || id != expected {
		t.Fatalf("receipt replay: %s %v", id, err)
	}
}
