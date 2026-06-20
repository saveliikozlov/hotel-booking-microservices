package cdc

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	sharedcdc "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/cdc"
	"github.com/google/uuid"
)

const guestIDText = "cccccccc-cccc-cccc-cccc-ccccccccccc1"

type fakeGuestWriter struct {
	guests  []app.GuestReplica
	applied bool
	err     error
}

func (f *fakeGuestWriter) UpsertGuestReplica(_ context.Context, guest app.GuestReplica) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	f.guests = append(f.guests, guest)
	return f.applied, nil
}

func TestGuestProjectorUpsertsParsedGuest(t *testing.T) {
	writer := &fakeGuestWriter{applied: true}
	projector := NewGuestProjector(writer, discardLogger())
	value := []byte(`{"id":"` + guestIDText + `","first_name":"Ada","last_name":"Lovelace","email":"ada@example.com","phone":"+380000000001","created_at":"2026-06-20T12:30:45.123456Z","__lsn":101,"__deleted":"false"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Value: value}); err != nil {
		t.Fatalf("Project: %v", err)
	}
	if len(writer.guests) != 1 {
		t.Fatalf("upserts = %d, want 1", len(writer.guests))
	}
	got := writer.guests[0]
	if got.ID != uuid.MustParse(guestIDText) || got.FirstName != "Ada" || got.LastName != "Lovelace" {
		t.Fatalf("guest identity = %+v", got)
	}
	if got.Email != "ada@example.com" || got.Phone != "+380000000001" {
		t.Fatalf("guest contacts = %+v", got)
	}
	if got.ReplicaLSN != 101 || got.IsDeleted {
		t.Fatalf("guest CDC metadata = %+v", got)
	}
	wantTime := time.Date(2026, 6, 20, 12, 30, 45, 123456000, time.UTC)
	if !got.CreatedAt.Equal(wantTime) {
		t.Fatalf("created_at = %s, want %s", got.CreatedAt, wantTime)
	}
}

func TestGuestProjectorDeleteUsesMessageKey(t *testing.T) {
	writer := &fakeGuestWriter{applied: true}
	projector := NewGuestProjector(writer, discardLogger())
	key := []byte(`{"id":"` + guestIDText + `"}`)
	value := []byte(`{"__lsn":102,"__deleted":"true"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Key: key, Value: value}); err != nil {
		t.Fatalf("Project: %v", err)
	}
	if len(writer.guests) != 1 || writer.guests[0].ID != uuid.MustParse(guestIDText) || !writer.guests[0].IsDeleted {
		t.Fatalf("delete projection = %+v", writer.guests)
	}
}

func TestGuestProjectorLogsSkippedStaleLSN(t *testing.T) {
	var logs bytes.Buffer
	projector := NewGuestProjector(
		&fakeGuestWriter{applied: false},
		slog.New(slog.NewTextHandler(&logs, nil)),
	)
	value := []byte(`{"id":"` + guestIDText + `","__lsn":99,"__deleted":"false"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Value: value}); err != nil {
		t.Fatalf("Project: %v", err)
	}
	if !strings.Contains(logs.String(), "cdc guest replica upsert skipped") {
		t.Fatalf("logs = %q, want skipped message", logs.String())
	}
}

func TestGuestProjectorDoesNotLogCompletionWhenWriteFails(t *testing.T) {
	var logs bytes.Buffer
	projector := NewGuestProjector(
		&fakeGuestWriter{err: errors.New("database unavailable")},
		slog.New(slog.NewTextHandler(&logs, nil)),
	)
	value := []byte(`{"id":"` + guestIDText + `","__lsn":103,"__deleted":"false"}`)

	if err := projector.Project(context.Background(), sharedcdc.Message{Value: value}); err == nil {
		t.Fatal("Project succeeded, want write error")
	}
	if strings.Contains(logs.String(), "upsert applied") || strings.Contains(logs.String(), "upsert skipped") {
		t.Fatalf("logs = %q, must not report completion", logs.String())
	}
}

func TestGuestProjectorRejectsInvalidJSON(t *testing.T) {
	projector := NewGuestProjector(&fakeGuestWriter{}, discardLogger())
	if err := projector.Project(context.Background(), sharedcdc.Message{Value: []byte(`{not json`)}); err == nil {
		t.Fatal("Project accepted invalid JSON")
	}
}
