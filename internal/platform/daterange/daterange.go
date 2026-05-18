package daterange

import (
	"strings"
	"time"
)

const Layout = "2006-01-02"

func Parse(value string) (time.Time, error) {
	return time.Parse(Layout, strings.TrimSpace(value))
}

func Format(value time.Time) string {
	return value.UTC().Format(Layout)
}

func TodayUTC(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func Nights(checkIn, checkOut time.Time) int {
	return int(checkOut.Sub(checkIn).Hours() / 24)
}

func Validate(checkInText, checkOutText string, now time.Time) (time.Time, time.Time, string) {
	checkIn, err := Parse(checkInText)
	if err != nil {
		return time.Time{}, time.Time{}, "checkIn must use YYYY-MM-DD"
	}
	checkOut, err := Parse(checkOutText)
	if err != nil {
		return time.Time{}, time.Time{}, "checkOut must use YYYY-MM-DD"
	}
	if checkIn.Before(TodayUTC(now)) {
		return time.Time{}, time.Time{}, "checkInDate must not be in the past"
	}
	if !checkOut.After(checkIn) {
		return time.Time{}, time.Time{}, "checkOutDate must be after checkInDate"
	}
	return checkIn, checkOut, ""
}
