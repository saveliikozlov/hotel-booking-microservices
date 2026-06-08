package app_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
)

func TestHandlerHandleLogsEventAndReturnsNil(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	handler := app.NewHandler(logger)

	event := contract.BookingCreated{
		BookingID: "booking-1",
		RoomID:    "room-1",
		Status:    "Pending",
		CreatedAt: time.Now(),
	}
	if err := handler.Handle(context.Background(), event); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if !strings.Contains(buf.String(), "booking-1") {
		t.Errorf("log output %q should mention the bookingId", buf.String())
	}
}
