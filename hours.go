package dial

import (
	"cmp"
	"fmt"
	"iter"
	"math"
	"slices"
	"time"
)

// Week holds the working hours of each day of the week, indexed by
// [time.Weekday]. A span that crosses midnight belongs to the day on which it
// starts. Overlapping spans count once.
type Week [7][]Span

// MondayToFriday returns a Week with the same spans on each of those days.
func MondayToFriday(spans ...Span) Week {
	var w Week
	for d := time.Monday; d <= time.Friday; d++ {
		w[d] = slices.Clone(spans)
	}
	return w
}

// Schedule is the data of [Hours].
type Schedule struct {
	// Week holds the regular hours. At least one day must have some.
	Week Week
	// Location is the time zone of the hours. It is required.
	Location *time.Location
	// Calendar supplies holidays, on which nothing starts, and extra working
	// days. Its weekend does not matter here: Week says which days of the
	// week are worked. Nil means neither.
	Calendar *Calendar
	// ExtraDay holds the hours of the calendar's extra working days. If it is
	// empty they have the hours of their day of the week, which must then
	// have some.
	ExtraDay []Span
}

// Hours measures working time, as a service-level agreement counts it. It is
// immutable and safe for concurrent use.
//
// Like a [Window], Hours are open at an instant if the clock on the wall shows
// a time within the hours of the day. Durations are elapsed time, so on the day
// of a clock change a span that includes the change is an hour shorter or
// longer than its ends suggest.
type Hours struct {
	loc   *time.Location
	cal   *Calendar
	week  [7][]stretch
	extra []stretch
}

// stretch is a merged span in seconds from the midnight of its day.
type stretch struct{ start, end int64 }

// NewHours returns the hours described by s, which it copies.
func NewHours(s Schedule) (*Hours, error) {
	if s.Location == nil {
		return nil, fmt.Errorf("%w: a schedule needs a location", ErrHours)
	}
	h := &Hours{loc: s.Location, cal: s.Calendar}
	if h.cal == nil {
		h.cal = &Calendar{}
	}
	var err error
	worked := false
	for d, spans := range s.Week {
		if h.week[d], err = merge(spans); err != nil {
			return nil, err
		}
		worked = worked || len(spans) > 0
	}
	if !worked {
		return nil, fmt.Errorf("%w: the week has no working hours", ErrHours)
	}
	if h.extra, err = merge(s.ExtraDay); err != nil {
		return nil, err
	}
	for _, day := range h.cal.workdays {
		if len(h.stretches(day)) == 0 {
			return nil, fmt.Errorf("%w: %v is an extra working day without hours, set ExtraDay", ErrHours, Date{day})
		}
	}
	return h, nil
}

func merge(spans []Span) ([]stretch, error) {
	var out []stretch
	for _, s := range spans {
		if err := s.check(); err != nil {
			return nil, err
		}
		start, end := s.seconds()
		out = append(out, stretch{start, end})
	}
	slices.SortFunc(out, func(a, b stretch) int { return cmp.Compare(a.start, b.start) })
	n := 0
	for _, s := range out {
		if n > 0 && s.start <= out[n-1].end {
			out[n-1].end = max(out[n-1].end, s.end)
			continue
		}
		out[n] = s
		n++
	}
	return out[:n], nil
}

// stretches returns the hours that start on day.
func (h *Hours) stretches(day int) []stretch {
	switch {
	case has(h.cal.holidays, day):
		return nil
	case len(h.extra) > 0 && has(h.cal.workdays, day):
		return h.extra
	}
	return h.week[weekday(day)]
}

// open iterates over the working time from t on, as disjoint intervals in
// order. Adjacent ones may touch. It covers the years 1 to 9999.
func (h *Hours) open(t time.Time) iter.Seq2[time.Time, time.Time] {
	return func(yield func(from, to time.Time) bool) {
		// Within one period of the zone the clock runs evenly, so wall time
		// intervals map to intervals of time. A repeated hour appears once in
		// each of two periods.
		if t.Year() < 1 {
			t = Date{}.In(h.loc)
		}
		for t := t.In(h.loc); ; {
			z := zoneAt(t)
			done := t.Unix() + z.offset // Wall time up to which all is said.
			// A span of the day before may still be running.
			day := int(floorDiv(done, daySeconds)) + unixDay - 1
			for ; ; day++ {
				if day > maxDay {
					return
				}
				midnight := int64(day-unixDay) * daySeconds
				if z.ends && midnight-z.offset >= z.end {
					break
				}
				for _, s := range h.stretches(day) {
					start, end := max(midnight+s.start, done), midnight+s.end
					if end <= start {
						continue
					}
					done = end
					from, to := start-z.offset, end-z.offset
					if z.ends {
						if to = min(to, z.end); from >= to {
							break
						}
					}
					// t may have a fraction of a second.
					first := time.Unix(from, 0).In(h.loc)
					if first.Before(t) {
						first = t
					}
					if !yield(first, time.Unix(to, 0).In(h.loc)) {
						return
					}
				}
			}
			t = time.Unix(z.end, 0).In(h.loc)
		}
	}
}

// Open reports whether t is within working hours.
func (h *Hours) Open(t time.Time) bool {
	day, tod := wallOf(t.In(h.loc))
	sec := int64(tod / time.Second)
	within := func(day int, sec int64) bool {
		return slices.ContainsFunc(h.stretches(day), func(s stretch) bool { return s.start <= sec && sec < s.end })
	}
	return within(day, sec) || within(day-1, sec+daySeconds)
}

// NextOpen returns t if it is within working hours, and else the instant at
// which they next begin. It returns the zero time if that is after year 9999.
func (h *Hours) NextOpen(t time.Time) time.Time {
	for from := range h.open(t) {
		return from
	}
	return time.Time{}
}

// Between returns the working time from from to to. If to is before from, it
// is minus the working time from to to from. Like [time.Time.Sub] it stops at
// the largest Duration, about 292 years. The cost grows with the number of days
// between the two.
func (h *Hours) Between(from, to time.Time) time.Duration {
	if to.Before(from) {
		return -h.Between(to, from)
	}
	var sum time.Duration
	for a, b := range h.open(from) {
		if !a.Before(to) {
			break
		}
		if b.After(to) {
			b = to
		}
		if sum += b.Sub(a); sum < 0 {
			return math.MaxInt64
		}
	}
	return sum
}

// Add returns the instant at which d of working time has passed since t: the
// first one for which Between(t, x) is d. Work that ends exactly at closing
// time is due then, not at the next opening, and Add(t, 0) is t. It fails if d
// is negative or if the instant is after year 9999.
func (h *Hours) Add(t time.Time, d time.Duration) (time.Time, error) {
	if d < 0 {
		return time.Time{}, fmt.Errorf("%w: negative working time %v", ErrHours, d)
	}
	if d == 0 {
		return t, nil
	}
	for a, b := range h.open(t) {
		n := b.Sub(a)
		if d <= n {
			return a.Add(d), nil
		}
		d -= n
	}
	return time.Time{}, fmt.Errorf("%w: the deadline is after year 9999", ErrHours)
}
