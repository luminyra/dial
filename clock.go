package dial

import (
	"fmt"
	"strings"
	"time"
)

// Clock is a local time of day in minutes after midnight, from 0 for 00:00 to
// 24*60 for 24:00, the end of the day. It encodes as text such as "22:00".
type Clock int

const dayMinutes = 24 * 60

// ParseClock parses a time of day in the form 09:30, with two digits each.
// 24:00 is accepted as the end of the day.
func ParseClock(s string) (Clock, error) {
	if len(s) == 5 && s[2] == ':' {
		h, ok1 := digits(s[:2])
		m, ok2 := digits(s[3:])
		if c := Clock(h*60 + m); ok1 && ok2 && m < 60 && c.valid() {
			return c, nil
		}
	}
	return 0, fmt.Errorf("%w: %s, expected a time such as 09:30", ErrHours, quote(s))
}

func (c Clock) valid() bool { return c >= 0 && c <= dayMinutes }

// String returns c in the form 09:30.
func (c Clock) String() string {
	if !c.valid() {
		return fmt.Sprintf("Clock(%d)", int(c))
	}
	return fmt.Sprintf("%02d:%02d", int(c)/60, int(c)%60)
}

// MarshalText encodes c in the form 09:30.
func (c Clock) MarshalText() ([]byte, error) {
	if !c.valid() {
		return nil, fmt.Errorf("%w: %v is not within a day", ErrHours, c)
	}
	return []byte(c.String()), nil
}

// UnmarshalText decodes the form accepted by [ParseClock]. On error c is
// unchanged.
func (c *Clock) UnmarshalText(text []byte) error {
	v, err := ParseClock(string(text))
	if err == nil {
		*c = v
	}
	return err
}

// Span is a part of the day in local time. It includes Start and excludes End.
// If End is not after Start the span crosses midnight and ends on the next
// day: 22:00-07:00 is a night. It encodes as text such as "22:00-07:00". The
// zero Span is invalid.
type Span struct {
	Start Clock
	End   Clock
}

// ParseSpan parses a span in the form 22:00-07:00. The whole day is
// 00:00-24:00. Equal ends are an error, since they could mean the whole day as
// well as nothing.
func ParseSpan(s string) (Span, error) {
	from, to, _ := strings.Cut(s, "-")
	start, err1 := ParseClock(from)
	end, err2 := ParseClock(to)
	span := Span{start, end}
	if err1 != nil || err2 != nil {
		return Span{}, fmt.Errorf("%w: %s, expected a span such as 09:00-17:30", ErrHours, quote(s))
	}
	return span, span.check()
}

// MustSpan is like [ParseSpan] but panics if s is not a valid span. Use it for
// constants, not for input.
func MustSpan(s string) Span {
	span, err := ParseSpan(s)
	if err != nil {
		panic(err)
	}
	return span
}

func (s Span) check() error {
	if !s.Start.valid() || !s.End.valid() || s.Start == dayMinutes || s.Start == s.End {
		return fmt.Errorf("%w: span %v must start before 24:00 and not end at the same time", ErrHours, s)
	}
	return nil
}

// seconds returns the ends of s in seconds from the midnight before Start.
func (s Span) seconds() (start, end int64) {
	start, end = int64(s.Start)*60, int64(s.End)*60
	if end <= start {
		end += daySeconds
	}
	return start, end
}

// String returns s in the form 22:00-07:00.
func (s Span) String() string { return s.Start.String() + "-" + s.End.String() }

// MarshalText encodes s in the form 22:00-07:00.
func (s Span) MarshalText() ([]byte, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	return []byte(s.String()), nil
}

// UnmarshalText decodes the form accepted by [ParseSpan]. On error s is
// unchanged.
func (s *Span) UnmarshalText(text []byte) error {
	v, err := ParseSpan(string(text))
	if err == nil {
		*s = v
	}
	return err
}

// zone describes the clocks of a location around an instant: they show UTC
// plus offset until the Unix time end, if there is one.
type zone struct {
	offset int64
	end    int64
	ends   bool
}

func zoneAt(t time.Time) zone {
	_, offset := t.Zone()
	_, end := t.ZoneBounds()
	return zone{int64(offset), end.Unix(), !end.IsZero()}
}
