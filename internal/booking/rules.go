package booking

import (
	"errors"
	"time"
)

const (
	PendingBookingTTL = 5 * time.Minute
)

type Status string

const (
	StatusPending   Status = "Pending"
	StatusConfirmed Status = "Confirmed"
	StatusCancelled Status = "Cancelled"
	StatusExpired   Status = "Expired"
	StatusCompleted Status = "Completed"
)

var (
	ErrInvalidTransition = errors.New("invalid booking status transition")
	ErrExpiredPending    = errors.New("pending booking has expired")
)

func TotalPriceCents(pricePerNightCents int, nights int) int {
	return pricePerNightCents * nights
}

func Overlaps(existingIn, existingOut, requestIn, requestOut time.Time) bool {
	return existingIn.Before(requestOut) && existingOut.After(requestIn)
}

func BlocksAvailability(status Status, expiresAt *time.Time, now time.Time) bool {
	switch status {
	case StatusConfirmed:
		return true
	case StatusPending:
		return expiresAt != nil && expiresAt.After(now)
	default:
		return false
	}
}

func CanConfirm(status Status, expiresAt *time.Time, now time.Time) error {
	if status != StatusPending {
		return ErrInvalidTransition
	}
	if expiresAt == nil || !expiresAt.After(now) {
		return ErrExpiredPending
	}
	return nil
}

func CanCancel(status Status) error {
	if status != StatusPending && status != StatusConfirmed {
		return ErrInvalidTransition
	}
	return nil
}

func CanComplete(status Status) error {
	if status != StatusConfirmed {
		return ErrInvalidTransition
	}
	return nil
}
