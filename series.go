package dial

import (
	"iter"
	"time"
)

// Series is the sequence of the occurrences of a [Set], in order and without
// repetition. It computes them as they are asked for, so endless rules are
// fine. A Series is immutable and safe for concurrent use.
//
// Its Next method has the form that schedulers commonly expect, such as the
// Schedule interface of github.com/luminyra/tick.
//
// Rules count in local time. An occurrence at a time that a forward clock
// change skips happens at the change, and several of them are one occurrence.
// An occurrence at a time that a backward change repeats happens in the first
// pass only, which also holds for rules that repeat hourly or faster: they
// pause during the second pass. Give the set a start in UTC to count elapsed
// time instead.
//
// Every enumeration ends: with year 9999 at the latest, and earlier if the rule
// can have no more occurrences. An Hourly, Minutely or Secondly rule also ends
// once it has had no occurrence for 400 years.
type Series struct {
	loc     *time.Location
	allDay  bool
	start   time.Time
	plan    *plan       // Nil without a rule.
	dates   []time.Time // RDATE, less EXDATE, sorted.
	removed map[int64]struct{}
}

func (s *Series) isRemoved(t time.Time) bool {
	_, ok := s.removed[t.Unix()]
	return ok
}

// All iterates over all occurrences. An endless rule yields until year 9999,
// so stop the loop earlier.
func (s *Series) All() iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) { s.each(nil, yield) }
}

// After iterates over the occurrences strictly after t. It starts there at once,
// however long ago the series began, except that the first call for a rule with
// a Count enumerates the rule to find its end.
func (s *Series) After(t time.Time) iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) { s.each(&t, yield) }
}

// Between iterates over the occurrences from from, inclusive, to to,
// exclusive.
func (s *Series) Between(from, to time.Time) iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) {
		for t := range s.After(from.Add(-1)) {
			if !t.Before(to) || !yield(t) {
				return
			}
		}
	}
}

// Next returns the first occurrence strictly after t, in the location of the
// start. It returns the zero time if there is none.
func (s *Series) Next(t time.Time) time.Time {
	for next := range s.After(t) {
		return next
	}
	return time.Time{}
}

// each merges the rule and the added dates and leaves out the removed ones.
func (s *Series) each(after *time.Time, yield func(time.Time) bool) {
	dates := s.dates
	for after != nil && len(dates) > 0 && !dates[0].After(*after) {
		dates = dates[1:]
	}
	if s.plan != nil {
		stopped := false
		s.plan.each(after, func(t time.Time) bool {
			for len(dates) > 0 && !dates[0].After(t) {
				d := dates[0]
				dates = dates[1:]
				if d.Equal(t) {
					break // The rule yields it.
				}
				if !yield(d) {
					stopped = true
					return false
				}
			}
			stopped = !s.isRemoved(t) && !yield(t)
			return !stopped
		})
		if stopped {
			return
		}
	}
	for _, d := range dates {
		if !yield(d) {
			return
		}
	}
}
