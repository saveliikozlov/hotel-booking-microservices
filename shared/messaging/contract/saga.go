package contract

const (
	SagaExchange = "team-04.saga.events"

	GuestCommandsQueue        = "team-04.guest.commands"
	HotelCommandsQueue        = "team-04.hotel.commands"
	NotificationCommandsQueue = "team-04.notification.commands"
	BookingRepliesQueue       = "team-04.booking.replies"

	GuestCommandsDLQ        = "team-04.guest.commands.dlq"
	HotelCommandsDLQ        = "team-04.hotel.commands.dlq"
	NotificationCommandsDLQ = "team-04.notification.commands.dlq"
	BookingRepliesDLQ       = "team-04.booking.replies.dlq"

	EventValidateGuests        = "saga.validate-guests"
	EventGuestsValidated       = "saga.guests-validated"
	EventGuestValidationFailed = "saga.guest-validation-failed"
	EventReserveRoom           = "saga.reserve-room"
	EventRoomReserved          = "saga.room-reserved"
	EventRoomReservationFailed = "saga.room-reservation-failed"
	EventReleaseRoom           = "saga.release-room"
	EventRoomReleased          = "saga.room-released"
	EventBookingConfirmed      = "saga.booking-confirmed"
	EventNotificationSent      = "saga.notification-sent"
	EventNotificationFailed    = "saga.notification-failed"
)

type ValidateGuests struct {
	BookingID string   `json:"bookingId"`
	GuestIDs  []string `json:"guestIds"`
}

type GuestsValidated struct {
	BookingID  string `json:"bookingId"`
	GuestCount int    `json:"guestCount"`
}

type GuestValidationFailed struct {
	BookingID       string   `json:"bookingId"`
	MissingGuestIDs []string `json:"missingGuestIds"`
}

type ReserveRoom struct {
	BookingID    string `json:"bookingId"`
	RoomID       string `json:"roomId"`
	CheckInDate  string `json:"checkInDate"`
	CheckOutDate string `json:"checkOutDate"`
	GuestCount   int    `json:"guestCount"`
}

type RoomReserved struct {
	BookingID     string `json:"bookingId"`
	ReservationID string `json:"reservationId"`
}

type RoomReservationFailed struct {
	BookingID string `json:"bookingId"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}

type ReleaseRoom struct {
	BookingID     string `json:"bookingId"`
	ReservationID string `json:"reservationId"`
	Reason        string `json:"reason"`
}

type RoomReleased struct {
	BookingID     string `json:"bookingId"`
	ReservationID string `json:"reservationId"`
}

type BookingConfirmed struct {
	BookingID       string   `json:"bookingId"`
	RoomID          string   `json:"roomId"`
	CheckInDate     string   `json:"checkInDate"`
	CheckOutDate    string   `json:"checkOutDate"`
	GuestIDs        []string `json:"guestIds"`
	TotalPriceCents int      `json:"totalPriceCents"`
}

type NotificationSent struct {
	BookingID string `json:"bookingId"`
}

type NotificationFailed struct {
	BookingID string `json:"bookingId"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}
