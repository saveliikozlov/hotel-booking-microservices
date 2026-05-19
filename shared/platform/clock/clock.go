package clock

import "time"

// Clock is a function that returns the current time. Inject a fixed-time
// function in tests; pass System() in production.
type Clock func() time.Time

func System() Clock {
	return time.Now
}
