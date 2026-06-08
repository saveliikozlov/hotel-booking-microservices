package rabbitmq

import (
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

func TestBuildPublishingSetsHeadersAndProps(t *testing.T) {
	tp := "00-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-bbbbbbbbbbbbbbbb-01"
	cid := "corr-123"
	id := uuid.New()
	msg := app.OutboxMessage{
		ID:            id,
		EventType:     contract.EventType,
		Payload:       []byte(`{"bookingId":"x"}`),
		Traceparent:   &tp,
		CorrelationID: &cid,
	}

	pub := buildPublishing(msg)

	if pub.ContentType != "application/json" {
		t.Errorf("ContentType = %q, want application/json", pub.ContentType)
	}
	if pub.DeliveryMode != amqp.Persistent {
		t.Errorf("DeliveryMode = %d, want %d (persistent)", pub.DeliveryMode, amqp.Persistent)
	}
	if pub.MessageId != id.String() {
		t.Errorf("MessageId = %q, want %q", pub.MessageId, id.String())
	}
	if string(pub.Body) != `{"bookingId":"x"}` {
		t.Errorf("Body = %q, want the payload", pub.Body)
	}
	if got := pub.Headers[contract.HeaderEventType]; got != contract.EventType {
		t.Errorf("event_type header = %v, want %q", got, contract.EventType)
	}
	if got := pub.Headers[contract.HeaderTraceparent]; got != tp {
		t.Errorf("traceparent header = %v, want %q", got, tp)
	}
	if got := pub.Headers[contract.HeaderCorrelationID]; got != cid {
		t.Errorf("correlation_id header = %v, want %q", got, cid)
	}
}

func TestBuildPublishingOmitsNilHeaders(t *testing.T) {
	msg := app.OutboxMessage{
		ID:        uuid.New(),
		EventType: contract.EventType,
		Payload:   []byte(`{}`),
	}

	pub := buildPublishing(msg)

	if _, ok := pub.Headers[contract.HeaderTraceparent]; ok {
		t.Error("traceparent header should be absent when nil")
	}
	if _, ok := pub.Headers[contract.HeaderCorrelationID]; ok {
		t.Error("correlation_id header should be absent when nil")
	}
	if got := pub.Headers[contract.HeaderEventType]; got != contract.EventType {
		t.Errorf("event_type header = %v, want %q", got, contract.EventType)
	}
}
