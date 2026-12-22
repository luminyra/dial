package dial

import (
	"fmt"
	"iter"
	"time"
)

// Freq is a unit of the calendar in which something repeats.
type Freq uint8

// The frequencies of RFC 5545. A [Cycle] takes Daily to Yearly.
const (
	Secondly Freq = iota + 1
	Minutely
	Hourly
	Daily
	Weekly
	Monthly
	Yearly
)

var freqNames = [...]string{"", "SECONDLY", "MINUTELY", "HOURLY", "DAILY", "WEEKLY", "MONTHLY", "YEARLY"}

// String returns the name of f in RFC 5545, such as MONTHLY.
func (f Freq) String() string {
	if f < Secondly || f > Yearly {
		return fmt.Sprintf("Freq(%d)", uint8(f))
	}
	return freqNames[f]
}

// Cycle divides time into the consecutive billing periods of a subscription.
// Every boundary is computed from the anchor, so an anchor on the 31st bills on
// the last day of shorter months and returns to the 31st, and an anchor on
// February 29 returns to it in each leap year. Boundaries keep the local time
// of day of the anchor across clock changes. A Cycle is immutable, compares
// equal to one built alike and is safe for concurrent use. The zero Cycle has
// no periods.
type Cycle struct {
	anchor time.Time
	day    int
	tod    time.Duration
	every  int
	freq   Freq
}

// NewCycle returns the cycle whose period 0 starts at anchor and whose periods
// last every days, weeks, months or years; for example, 3 and [Monthly] bill
// each quarter. The location of anchor decides the dates and the time of day,
// so pass anchor.In(loc) for the customer's or the merchant's zone, or
// [Date.In] for periods that start with the day.
func NewCycle(anchor time.Time, every int, unit Freq) (Cycle, error) {
	anchor = anchor.Round(0) // Drop the monotonic reading, so that cycles compare.
	day, tod := wallOf(anchor)
	switch {
	case unit < Daily || unit > Yearly:
		return Cycle{}, fmt.Errorf("%w: unit %v, expected Daily, Weekly, Monthly or Yearly", ErrCycle, unit)
	case every < 1 || every > maxDay:
		return Cycle{}, fmt.Errorf("%w: every %d %v", ErrCycle, every, unit)
	case anchor.IsZero() || day < 0 || day > maxDay:
		return Cycle{}, fmt.Errorf("%w: the anchor must be set and lie in the years 1 to 9999", ErrCycle)
	}
	return Cycle{anchor, day, tod, every, unit}, nil
}

// Period is a half-open interval of time: it includes Start and excludes End,
// which is the Start of the next period. An instant is therefore in exactly
// one period of a cycle.
type Period struct {
	// Index counts periods from 0, the one that starts at the anchor.
	// Periods before the anchor have negative indexes.
	Index int
	Start time.Time
	End   time.Time
}

// Contains reports whether t is in p: not before Start, and before End.
func (p Period) Contains(t time.Time) bool { return !t.Before(p.Start) && t.Before(p.End) }

// IsZero reports whether p is the zero Period, which stands for no period.
func (p Period) IsZero() bool { return p.Index == 0 && p.Start.IsZero() && p.End.IsZero() }

// boundary returns the start of period n, and false if that is outside the
// years 1 to 9999.
func (c Cycle) boundary(n int) (time.Time, bool) {
	if n == 0 {
		// Exactly the anchor, even in the second pass of a repeated hour.
		return c.anchor, c.every > 0
	}
	// Bounding n first keeps the products below from overflowing.
	if c.every == 0 || n > maxDay/c.every || n < -maxDay/c.every {
		return time.Time{}, false
	}
	day, step := c.day, n*c.every
	switch c.freq {
	case Daily:
		day += step
	case Weekly:
		day += 7 * step
	case Monthly:
		day = addMonths(day, step)
	default:
		day = addMonths(day, 12*step)
	}
	if day < 0 || day > maxDay {
		return time.Time{}, false
	}
	return resolve(day, c.tod, c.anchor.Location()), true
}

// Period returns period n. Period 0 starts at the anchor, and n may be
// negative. It returns the zero Period if either end is outside the years 1 to
// 9999.
//
// A period is empty if its zone skipped the whole of it, as Samoa skipped
// December 30 of 2011: no instant is in such a daily period.
func (c Cycle) Period(n int) Period {
	start, ok1 := c.boundary(n)
	end, ok2 := c.boundary(n + 1)
	if !ok1 || !ok2 {
		return Period{}
	}
	return Period{n, start, end}
}

// PeriodAt returns the period that contains t, which has a negative index if t
// is before the anchor. It returns the zero Period if that period reaches
// outside the years 1 to 9999. The cost does not depend on the distance to the
// anchor.
func (c Cycle) PeriodAt(t time.Time) Period {
	if c.every == 0 {
		return Period{}
	}
	t = t.In(c.anchor.Location())
	if y := t.Year(); y < 1 || y > 9999 {
		return Period{}
	}
	// The local date gives the index to within one: only the time of day,
	// the length of the month and a clock change are left out.
	day := DateOf(t).days
	var n int
	switch c.freq {
	case Daily:
		n = day - c.day
	case Weekly:
		n = floorDiv(day-c.day, 7)
	default:
		y, m, _ := civil(day)
		y0, m0, _ := civil(c.day)
		n = (y-y0)*12 + int(m-m0)
		if c.freq == Yearly {
			n = floorDiv(n, 12)
		}
	}
	n = floorDiv(n, c.every) + 1
	for {
		if start, ok := c.boundary(n); ok && !t.Before(start) {
			return c.Period(n)
		} else if !ok && n < 0 {
			return Period{}
		}
		n--
	}
}

// Periods returns the consecutive periods from period n onwards. They end with
// year 9999, so stop the loop earlier.
func (c Cycle) Periods(n int) iter.Seq[Period] {
	return func(yield func(Period) bool) {
		for ; ; n++ {
			if p := c.Period(n); p.IsZero() || !yield(p) {
				return
			}
		}
	}
}
