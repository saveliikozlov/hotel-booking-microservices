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
	publisher := &recordingPublisher{}
	handler := app.NewHandler(publisher, logger)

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
	if publisher.bookingID != "booking-1" {
		t.Fatalf("published booking ID = %q", publisher.bookingID)
	}
}

type recordingPublisher struct {
	bookingID string
}

func (p *recordingPublisher) PublishNotificationSent(_ context.Context, bookingID string) error {
	p.bookingID = bookingID
	return nil
}
