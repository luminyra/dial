package dial

import (
	"errors"
	"fmt"
)

// Errors returned by this package wrap one of these sentinels, so test for
// them with [errors.Is]. The text says which part was wrong.
var (
	// ErrDate reports a date that does not exist, is malformed or lies
	// outside the years 1 to 9999.
	ErrDate = errors.New("dial: invalid date")
	// ErrCycle reports a billing cycle that cannot be built.
	ErrCycle = errors.New("dial: invalid cycle")
	// ErrRule reports a recurrence rule that is malformed or that RFC 5545
	// forbids.
	ErrRule = errors.New("dial: invalid recurrence rule")
	// ErrSet reports a recurrence set that is malformed or contradicts
	// itself.
	ErrSet = errors.New("dial: invalid recurrence set")
	// ErrUnsupported reports iCalendar text that may be valid but that this
	// package does not implement. It is never ignored silently.
	ErrUnsupported = errors.New("dial: unsupported")
	// ErrCalendar reports contradictory business-day data.
	ErrCalendar = errors.New("dial: invalid calendar")
	// ErrHours reports an invalid clock time, span, window or weekly
	// schedule, or a deadline that is never reached.
	ErrHours = errors.New("dial: invalid hours")
)

// quote returns s for an error message, shortened so that hostile input does
// not end up in full in a log.
func quote(s string) string {
	const limit = 40
	if len(s) > limit {
		return fmt.Sprintf("%q...", s[:limit])
	}
	return fmt.Sprintf("%q", s)
}
