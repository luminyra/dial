package dial

import (
	"fmt"
	"time"
)

// Window is a span of local time that recurs every day in one time zone, such
// as the quiet hours of a user or the hours in which a batch may run. It is
// open at an instant if the clock on the wall then shows a time within the
// span. A Window is immutable, compares with == and is safe for concurrent
// use. The zero Window is never open.
//
// The clock on the wall also decides around clock changes. A time that a
// forward change skips never shows, so a window that ends within the gap
// closes at the change. A time that a backward change repeats shows twice, so
// a window that lies within the repeated hour opens twice.
type Window struct {
	span Span
	loc  *time.Location
}

// NewWindow returns the window that is open during span in loc. It fails if the
// location is nil, or if the span is invalid or the whole day, since such a
// window would never open or close.
func NewWindow(span Span, loc *time.Location) (Window, error) {
	if err := span.check(); err != nil {
		return Window{}, err
	}
	if loc == nil {
		return Window{}, fmt.Errorf("%w: a window needs a location", ErrHours)
	}
	if span == (Span{0, dayMinutes}) {
		return Window{}, fmt.Errorf("%w: a window cannot be the whole day", ErrHours)
	}
	return Window{span, loc}, nil
}

// Open reports whether the window is open at t.
func (w Window) Open(t time.Time) bool {
	if w.loc == nil {
		return false
	}
	h, m, _ := t.In(w.loc).Clock()
	c := Clock(h*60 + m)
	if w.span.Start < w.span.End {
		return c >= w.span.Start && c < w.span.End
	}
	return c >= w.span.Start || c < w.span.End
}

// OpenUntil returns the instant at which the window next closes if it is open
// at t, and the zero time if it is closed. At that instant it is closed: a
// notification held back until then can be sent.
func (w Window) OpenUntil(t time.Time) time.Time {
	if !w.Open(t) {
		return time.Time{}
	}
	return w.next(t, w.span.End, false)
}

// NextOpen returns t if the window is open at t, and else the instant at which
// it next opens. To find the opening after the current one, pass the result of
// [Window.OpenUntil]. The zero Window returns the zero time.
func (w Window) NextOpen(t time.Time) time.Time {
	if w.loc == nil {
		return time.Time{}
	}
	if w.Open(t) {
		return t
	}
	return w.next(t, w.span.Start, true)
}

// next returns the first instant after t at which Open becomes open, which
// happens when the clock reaches c or at a clock change.
func (w Window) next(t time.Time, c Clock, open bool) time.Time {
	t = t.In(w.loc)
	for {
		z := zoneAt(t)
		wall := t.Unix() + z.offset
		// c is not the time at t, so this is 1 to daySeconds-1 seconds.
		at := t.Unix() + mod(int64(c)*60-wall, daySeconds)
		if !z.ends || at < z.end {
			return time.Unix(at, 0).In(w.loc)
		}
		if t = time.Unix(z.end, 0).In(w.loc); w.Open(t) == open {
			return t
		}
	}
}
