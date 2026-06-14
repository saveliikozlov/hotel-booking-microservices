package app_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
)

func TestHandlerHandleLogsConsumedEventWithCorrelationID(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	store := &recordingStore{}
	handler := app.NewHandler(store, logger)

	event := contract.BookingConfirmed{
		BookingID:       "booking-1",
		RoomID:          "room-1",
		TotalPriceCents: 10000,
	}
	ctx := correlation.WithID(context.Background(), "corr-123")
	if err := handler.Handle(ctx, event); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	logged := buf.String()
	for _, want := range []string{"booking-1", "room-1", "10000", "corr-123"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log output %q should mention %q", logged, want)
		}
	}
	if store.event.BookingID != "booking-1" {
		t.Fatalf("stored event = %+v", store.event)
	}
}

type recordingStore struct {
	event contract.BookingConfirmed
}

func (s *recordingStore) DeliverConfirmation(_ context.Context, event contract.BookingConfirmed) error {
	s.event = event
	return nil
}
