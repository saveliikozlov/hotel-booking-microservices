package contract

import "time"

const (
	Team               = "team-04"
	Exchange           = "team-04.booking.events"
	RoutingKey         = "booking.created"
	Queue              = "team-04.notification.booking-created"
	DeadLetterExchange = "team-04.notification.dlx"
	DeadLetterQueue    = "team-04.notification.booking-created.dlq"
	EventType          = "booking.created"
	MaxRetries         = 3
)

const (
	HeaderTraceparent   = "traceparent"
	HeaderCorrelationID = "correlation_id"
	HeaderEventType     = "event_type"
)

type BookingCreated struct {
	BookingID       string    `json:"bookingId"`
	RoomID          string    `json:"roomId"`
	GuestIDs        []string  `json:"guestIds"`
	CheckInDate     string    `json:"checkInDate"`
	CheckOutDate    string    `json:"checkOutDate"`
	Status          string    `json:"status"`
	TotalPriceCents int       `json:"totalPriceCents"`
	CreatedAt       time.Time `json:"createdAt"`
}
