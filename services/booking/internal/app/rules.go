package app

import (
	"errors"
	"time"
)

type Status string

const (
	StatusPending    Status = "Pending"
	StatusCancelling Status = "Cancelling"
	StatusConfirmed  Status = "Confirmed"
	StatusCancelled  Status = "Cancelled"
	StatusExpired    Status = "Expired"
	StatusCompleted  Status = "Completed"
)

var (
	ErrInvalidTransition = errors.New("invalid booking status transition")
)

func TotalPriceCents(pricePerNightCents int, nights int) int {
	return pricePerNightCents * nights
}

func Overlaps(existingIn, existingOut, requestIn, requestOut time.Time) bool {
	return existingIn.Before(requestOut) && existingOut.After(requestIn)
}

func BlocksAvailability(status Status) bool {
	switch status {
	case StatusPending, StatusCancelling, StatusConfirmed:
		return true
	default:
		return false
	}
}
