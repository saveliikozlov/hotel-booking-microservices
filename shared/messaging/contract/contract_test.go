package contract_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
)

func TestTopologyNames(t *testing.T) {
	cases := map[string]string{
		"Team":               contract.Team,
		"Exchange":           contract.Exchange,
		"RoutingKey":         contract.RoutingKey,
		"Queue":              contract.Queue,
		"DeadLetterExchange": contract.DeadLetterExchange,
		"DeadLetterQueue":    contract.DeadLetterQueue,
		"EventType":          contract.EventType,
	}
	want := map[string]string{
		"Team":               "team-04",
		"Exchange":           "team-04.booking.events",
		"RoutingKey":         "booking.created",
		"Queue":              "team-04.notification.booking-created",
		"DeadLetterExchange": "team-04.notification.dlx",
		"DeadLetterQueue":    "team-04.notification.booking-created.dlq",
		"EventType":          "booking.created",
	}
	for k, got := range cases {
		if got != want[k] {
			t.Errorf("%s = %q, want %q", k, got, want[k])
		}
	}
	if contract.MaxRetries != 3 {
		t.Errorf("MaxRetries = %d, want 3", contract.MaxRetries)
	}
}

func TestTopologyInvariants(t *testing.T) {
	if contract.RoutingKey != contract.EventType {
		t.Errorf("RoutingKey %q must equal EventType %q", contract.RoutingKey, contract.EventType)
	}
	for _, name := range []string{contract.Exchange, contract.Queue, contract.DeadLetterExchange, contract.DeadLetterQueue} {
		if !strings.HasPrefix(name, contract.Team+".") {
			t.Errorf("name %q must start with team prefix %q", name, contract.Team+".")
		}
	}
	if !strings.HasSuffix(contract.DeadLetterQueue, ".dlq") {
		t.Errorf("DeadLetterQueue %q must end with .dlq", contract.DeadLetterQueue)
	}
	if contract.MaxRetries <= 0 {
		t.Errorf("MaxRetries = %d, must be > 0", contract.MaxRetries)
	}
}

func TestBookingCreatedJSONFieldNames(t *testing.T) {
	e := contract.BookingCreated{
		BookingID:       "b1",
		RoomID:          "r1",
		GuestIDs:        []string{"g1"},
		CheckInDate:     "2099-06-01",
		CheckOutDate:    "2099-06-03",
		Status:          "Pending",
		TotalPriceCents: 1600000,
		CreatedAt:       time.Date(2026, 6, 6, 0, 0, 0, 0, time.UTC),
	}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []string{
		"bookingId", "roomId", "guestIds", "checkInDate",
		"checkOutDate", "status", "totalPriceCents", "createdAt",
	}
	for _, k := range want {
		if _, ok := got[k]; !ok {
			t.Errorf("missing JSON field %q", k)
		}
	}
	if len(got) != len(want) {
		t.Errorf("field count = %d, want %d", len(got), len(want))
	}
}
