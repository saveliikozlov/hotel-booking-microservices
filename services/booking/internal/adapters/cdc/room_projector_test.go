package cdc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	sharedcdc "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/cdc"
	"github.com/google/uuid"
)

type fakeWriter struct {
	rooms   []app.RoomReplica
	applied bool
	err     error
}

func (f *fakeWriter) UpsertRoomReplica(_ context.Context, room app.RoomReplica) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	f.rooms = append(f.rooms, room)
	return f.applied, nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

const roomIDText = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"
const hotelIDText = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1"

func TestProjectInsertUpsertsParsedRoom(t *testing.T) {
	writer := &fakeWriter{}
	projector := NewRoomProjector(writer, discardLogger())

	value := []byte(`{"id":"` + roomIDText + `","hotel_id":"` + hotelIDText + `","room_number":"101","type":"Double","price_per_night_cents":10000,"max_guests":2,"__lsn":386493744,"__op":"c","__ts_ms":1,"__table":"rooms","__deleted":"false"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Value: value}); err != nil {
		t.Fatalf("Project: %v", err)
	}
	if len(writer.rooms) != 1 {
		t.Fatalf("upserts = %d, want 1", len(writer.rooms))
	}
	got := writer.rooms[0]
	if got.ID != uuid.MustParse(roomIDText) {
		t.Errorf("id = %s, want %s", got.ID, roomIDText)
	}
	if got.HotelID != uuid.MustParse(hotelIDText) {
		t.Errorf("hotel_id = %s, want %s", got.HotelID, hotelIDText)
	}
	if got.RoomNumber != "101" || got.Type != "Double" {
		t.Errorf("room_number/type = %q/%q, want 101/Double", got.RoomNumber, got.Type)
	}
	if got.PricePerNightCents != 10000 || got.MaxGuests != 2 {
		t.Errorf("price/max = %d/%d, want 10000/2", got.PricePerNightCents, got.MaxGuests)
	}
	if got.ReplicaLSN != 386493744 {
		t.Errorf("replica_lsn = %d, want 386493744", got.ReplicaLSN)
	}
	if got.IsDeleted {
		t.Error("is_deleted = true, want false")
	}
}

func TestProjectDeleteMarksRoomDeleted(t *testing.T) {
	writer := &fakeWriter{}
	projector := NewRoomProjector(writer, discardLogger())

	value := []byte(`{"id":"` + roomIDText + `","__lsn":386493999,"__op":"d","__deleted":"true"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Value: value}); err != nil {
		t.Fatalf("Project: %v", err)
	}
	if len(writer.rooms) != 1 {
		t.Fatalf("upserts = %d, want 1", len(writer.rooms))
	}
	got := writer.rooms[0]
	if got.ID != uuid.MustParse(roomIDText) {
		t.Errorf("id = %s, want %s", got.ID, roomIDText)
	}
	if !got.IsDeleted {
		t.Error("is_deleted = false, want true")
	}
	if got.ReplicaLSN != 386493999 {
		t.Errorf("replica_lsn = %d, want 386493999", got.ReplicaLSN)
	}
}

func TestProjectDeleteFallsBackToKeyForID(t *testing.T) {
	writer := &fakeWriter{}
	projector := NewRoomProjector(writer, discardLogger())

	key := []byte(`{"id":"` + roomIDText + `"}`)
	value := []byte(`{"__lsn":42,"__op":"d","__deleted":"true"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Key: key, Value: value}); err != nil {
		t.Fatalf("Project: %v", err)
	}
	if len(writer.rooms) != 1 || writer.rooms[0].ID != uuid.MustParse(roomIDText) {
		t.Fatalf("expected id from key, got %+v", writer.rooms)
	}
}

func TestProjectSkipsTombstone(t *testing.T) {
	writer := &fakeWriter{}
	projector := NewRoomProjector(writer, discardLogger())

	if err := projector.Project(context.Background(), sharedcdc.Message{Key: []byte(`{"id":"` + roomIDText + `"}`), Value: nil}); err != nil {
		t.Fatalf("Project tombstone: %v", err)
	}
	if len(writer.rooms) != 0 {
		t.Fatalf("tombstone should not upsert, got %d", len(writer.rooms))
	}
}

func TestProjectRejectsInvalidJSON(t *testing.T) {
	projector := NewRoomProjector(&fakeWriter{}, discardLogger())
	if err := projector.Project(context.Background(), sharedcdc.Message{Value: []byte(`{not json`)}); err == nil {
		t.Fatal("Project accepted invalid JSON")
	}
}

func TestProjectLogsAppliedUpsertAfterSuccessfulWrite(t *testing.T) {
	var logs bytes.Buffer
	projector := NewRoomProjector(
		&fakeWriter{applied: true},
		slog.New(slog.NewTextHandler(&logs, nil)),
	)
	value := []byte(`{"id":"` + roomIDText + `","__lsn":42,"__deleted":"false"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Value: value}); err != nil {
		t.Fatalf("Project: %v", err)
	}
	if !strings.Contains(logs.String(), "cdc room replica upsert applied") {
		t.Fatalf("logs = %q, want applied upsert message", logs.String())
	}
}

func TestProjectLogsSkippedUpsertForStaleLSN(t *testing.T) {
	var logs bytes.Buffer
	projector := NewRoomProjector(
		&fakeWriter{applied: false},
		slog.New(slog.NewTextHandler(&logs, nil)),
	)
	value := []byte(`{"id":"` + roomIDText + `","__lsn":42,"__deleted":"false"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Value: value}); err != nil {
		t.Fatalf("Project: %v", err)
	}
	if !strings.Contains(logs.String(), "cdc room replica upsert skipped") {
		t.Fatalf("logs = %q, want skipped upsert message", logs.String())
	}
}

func TestProjectDoesNotLogSuccessfulUpsertWhenWriteFails(t *testing.T) {
	var logs bytes.Buffer
	projector := NewRoomProjector(
		&fakeWriter{err: errors.New("database unavailable")},
		slog.New(slog.NewTextHandler(&logs, nil)),
	)
	value := []byte(`{"id":"` + roomIDText + `","__lsn":42,"__deleted":"false"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Value: value}); err == nil {
		t.Fatal("Project succeeded, want database error")
	}
	if strings.Contains(logs.String(), "upsert applied") || strings.Contains(logs.String(), "upsert skipped") {
		t.Fatalf("logs = %q, must not report a completed upsert", logs.String())
	}
}
