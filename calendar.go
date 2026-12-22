package dial

import (
	"fmt"
	"slices"
	"sort"
	"time"
)

// Days is the data of a [Calendar]. It decodes from JSON such as
//
//	{"holidays": ["2026-10-01"], "workdays": ["2026-10-10"]}
type Days struct {
	// Weekend lists the days of the week that are not worked, in JSON as
	// numbers from 0 for Sunday. Nil means Saturday and Sunday; use an empty
	// slice for a business that has no weekend.
	Weekend []time.Weekday `json:"weekend,omitzero"`
	// Holidays lists the dates that are not worked. A date that falls on a
	// weekend is harmless.
	Holidays []Date `json:"holidays,omitzero"`
	// Workdays lists the dates worked although they fall on a weekend, such
	// as the Saturdays that mainland China moves to make a longer holiday.
	Workdays []Date `json:"workdays,omitzero"`
}

// Calendar tells business days from other days. It is immutable and safe for
// concurrent use. The zero Calendar has a weekend of Saturday and Sunday and
// no holidays.
//
// This package ships no country's holidays. Governments announce them year by
// year and change them at short notice, they differ between regions and between
// exchanges, banks and employers, and a list compiled into a library would be
// wrong until every program was rebuilt. Load the list you answer for with
// [NewCalendar], and remember that dates past its last year count as ordinary
// weekdays.
type Calendar struct {
	// flip marks the weekdays, by bit, on which the weekend differs from
	// Saturday and Sunday, so that the zero value has the usual weekend.
	flip     uint8
	holidays []int // All holidays, sorted.
	workdays []int // All extra working days, sorted.
	off      []int // The holidays that are not on a weekend.
	on       []int // The working days that are.
}

const saturdaySunday = 1<<time.Saturday | 1<<time.Sunday

// NewCalendar returns the calendar with the given days. It copies them. It
// fails if a date is both a holiday and a working day, if every day of the week
// is on the weekend, or if a weekday is out of range. Repeated dates are
// allowed.
func NewCalendar(days Days) (*Calendar, error) {
	weekend := uint8(saturdaySunday)
	if days.Weekend != nil {
		weekend = 0
		for _, d := range days.Weekend {
			if d < time.Sunday || d > time.Saturday {
				return nil, fmt.Errorf("%w: weekday %d", ErrCalendar, int(d))
			}
			weekend |= 1 << d
		}
	}
	if weekend == 1<<7-1 {
		return nil, fmt.Errorf("%w: every day of the week is on the weekend", ErrCalendar)
	}
	c := &Calendar{
		flip:     weekend ^ saturdaySunday,
		holidays: dayNumbers(days.Holidays),
		workdays: dayNumbers(days.Workdays),
	}
	for _, d := range c.holidays {
		if has(c.workdays, d) {
			return nil, fmt.Errorf("%w: %v is both a holiday and a working day", ErrCalendar, Date{d})
		}
		if !c.weekend(d) {
			c.off = append(c.off, d)
		}
	}
	for _, d := range c.workdays {
		if c.weekend(d) {
			c.on = append(c.on, d)
		}
	}
	return c, nil
}

func dayNumbers(dates []Date) []int {
	days := make([]int, len(dates))
	for i, d := range dates {
		days[i] = d.days
	}
	slices.Sort(days)
	return slices.Compact(days)
}

func has(sorted []int, day int) bool {
	_, ok := slices.BinarySearch(sorted, day)
	return ok
}

func (c *Calendar) weekend(day int) bool {
	return (c.flip^saturdaySunday)>>weekday(day)&1 != 0
}

// IsBusinessDay reports whether d is worked: an extra working day, or a day
// that is neither on the weekend nor a holiday.
func (c *Calendar) IsBusinessDay(d Date) bool {
	if c.weekend(d.days) {
		return has(c.on, d.days)
	}
	return !has(c.off, d.days)
}

// Add returns the nth business day after d, or before d if n is negative. It
// is settlement on T+n: d itself is never counted, whether or not it is a
// business day, so one business day after a Saturday is the Monday. Add(d, 0)
// is d. For a convention that first moves d to a business day, use
// c.Add(c.OnOrAfter(d), n).
func (c *Calendar) Add(d Date, n int) Date {
	if n == 0 {
		return d
	}
	// More business days than any year up to 9999 is away. The bound keeps
	// the arithmetic from overflowing and still ends outside those years.
	n = max(min(n, 10_000_000), -10_000_000)
	count := n
	if n < 0 {
		count = -n
	}
	// Enough weeks to hold count business days and all exceptions.
	reach := 7 * ((count+len(c.off))/c.perWeek() + 2)
	i := sort.Search(reach, func(i int) bool {
		if n > 0 {
			return c.count(d.days+1, d.days+i+1) >= count
		}
		return c.count(d.days-i, d.days) >= count
	})
	if n < 0 {
		i = -i
	}
	return Date{d.days + i}
}

// Next returns the first business day after d.
func (c *Calendar) Next(d Date) Date { return c.Add(d, 1) }

// Prev returns the last business day before d.
func (c *Calendar) Prev(d Date) Date { return c.Add(d, -1) }

// OnOrAfter returns d if it is a business day, and else the next one.
func (c *Calendar) OnOrAfter(d Date) Date {
	if c.IsBusinessDay(d) {
		return d
	}
	return c.Next(d)
}

// OnOrBefore returns d if it is a business day, and else the previous one.
func (c *Calendar) OnOrBefore(d Date) Date {
	if c.IsBusinessDay(d) {
		return d
	}
	return c.Prev(d)
}

// Count returns the number of business days from from, inclusive, to to,
// exclusive. If to is before from, it is minus the number from to to from.
func (c *Calendar) Count(from, to Date) int {
	if to.Before(from) {
		return -c.count(to.days, from.days)
	}
	return c.count(from.days, to.days)
}

// count returns the number of business days in [from, to), from <= to.
func (c *Calendar) count(from, to int) int {
	within := func(sorted []int) int {
		i, _ := slices.BinarySearch(sorted, from)
		j, _ := slices.BinarySearch(sorted, to)
		return j - i
	}
	n := floorDiv(to-from, 7) * c.perWeek()
	for d := from + (to-from)/7*7; d < to; d++ {
		if !c.weekend(d) {
			n++
		}
	}
	return n - within(c.off) + within(c.on)
}

// perWeek returns the number of days worked in an ordinary week.
func (c *Calendar) perWeek() int {
	n := 0
	for d := range 7 {
		if !c.weekend(d) {
			n++
		}
	}
	return n
}
