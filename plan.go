package dial

import (
	"math/bits"
	"slices"
	"sort"
	"sync"
	"time"
)

// plan is a validated rule prepared for enumeration: the By parts as bit sets,
// and what they leave open filled in from the start.
type plan struct {
	freq     Freq
	interval int
	count    int
	until    time.Time // Zero means no end.
	lastDay  int       // No occurrence is on a later local day.
	start    time.Time
	startDay int
	startSec int

	// Restrictions on days. A zero set means that anything matches.
	months            uint16
	monthDays         signedSet
	yearDays          signedSet
	weekNos           signedSet
	byDay             bool
	weekdays          uint8        // Every such weekday, and
	nth               [7]signedSet // the numbered ones,
	nthInMonth        bool         // which count within the month or the year.
	weekStart         time.Weekday
	hours             []int // Sorted times of day, never empty
	minutes, seconds  []int // for the units that the frequency expands.
	hourSet           uint64
	minuteSet, secSet uint64
	setPos            []int

	uncounted func() *plan // Computes newUncounted once.
}

// signedSet is a set of numbers from 1 to 366 and from -1 to -366.
type signedSet struct {
	used     bool
	pos, neg [6]uint64
}

func newSignedSet(values []int) signedSet {
	s := signedSet{used: len(values) > 0}
	for _, v := range values {
		s.add(v)
	}
	return s
}

func (s *signedSet) add(v int) {
	s.used = true
	if v < 0 {
		s.neg[-v/64] |= 1 << (-v % 64)
	} else {
		s.pos[v/64] |= 1 << (v % 64)
	}
}

// has reports whether the ith of n things is in s, counted from either end.
func (s *signedSet) has(i, n int) bool {
	j := n - i + 1
	return s.pos[i/64]>>(i%64)&1 != 0 || s.neg[j/64]>>(j%64)&1 != 0
}

// newPlan prepares a valid rule.
func newPlan(r Rule, start time.Time, allDay bool) *plan {
	day, tod := wallOf(start)
	sec := int(tod / time.Second)
	p := &plan{
		freq: r.Freq, interval: max(r.Interval, 1), count: r.Count, lastDay: maxDay,
		start: start, startDay: day, startSec: sec,
		monthDays: newSignedSet(r.ByMonthDay), yearDays: newSignedSet(r.ByYearDay), weekNos: newSignedSet(r.ByWeekNo),
		weekStart: time.Monday,
		setPos:    slices.Clone(r.BySetPos),
	}
	if !r.Until.IsZero() {
		p.end(r.Until.last(start.Location()))
	}
	if r.WeekStart != nil {
		p.weekStart = *r.WeekStart
	}
	for _, m := range r.ByMonth {
		p.months |= 1 << m
	}
	for _, d := range r.ByDay {
		p.byDay = true
		if d.N == 0 {
			p.weekdays |= 1 << d.Day
		} else {
			p.nth[d.Day].add(d.N)
		}
	}
	p.nthInMonth = r.Freq == Monthly || p.months != 0
	if !p.byDay && !p.monthDays.used && !p.yearDays.used && !p.weekNos.used {
		_, m, d := civil(day)
		switch r.Freq {
		case Yearly:
			if p.months == 0 {
				p.months = 1 << m
			}
			p.monthDays.add(d)
		case Monthly:
			p.monthDays.add(d)
		case Weekly:
			p.byDay, p.weekdays = true, 1<<weekday(day)
		}
	}

	p.uncounted = sync.OnceValue(p.newUncounted)

	byHour, byMinute, bySecond := r.ByHour, r.ByMinute, r.BySecond
	if allDay {
		byHour, byMinute, bySecond = nil, nil, nil
	}
	p.hours, p.hourSet = clockPart(byHour, sec/3600, 23)
	p.minutes, p.minuteSet = clockPart(byMinute, sec/60%60, 59)
	p.seconds, p.secSet = clockPart(bySecond, sec%60, 59)
	return p
}

// clockPart returns the sorted values, or only the default if there are none,
// and the set of values, which is then empty.
func clockPart(values []int, start, limit int) ([]int, uint64) {
	if len(values) == 0 {
		return []int{start}, 0
	}
	var set uint64
	for _, v := range values {
		set |= 1 << min(v, limit)
	}
	var out []int
	for rest := set; rest != 0; rest &= rest - 1 {
		out = append(out, bits.TrailingZeros64(rest))
	}
	return out, set
}

// matches reports whether day passes every restriction on days.
func (p *plan) matches(day int) bool {
	y, m, d := civil(day)
	if p.months != 0 && p.months>>m&1 == 0 {
		return false
	}
	if p.monthDays.used && !p.monthDays.has(d, monthDays(y, m)) {
		return false
	}
	yearDay := 0
	if p.yearDays.used || p.byDay && !p.nthInMonth {
		yearDay = day - dayNumber(y, time.January, 1) + 1
	}
	if p.yearDays.used && !p.yearDays.has(yearDay, yearDays(y)) {
		return false
	}
	if p.byDay {
		wd := weekday(day)
		if p.weekdays>>wd&1 == 0 {
			// This is the ith such weekday from the start of the month or
			// year, and the jth from its end.
			i, n := d, monthDays(y, m)
			if !p.nthInMonth {
				i, n = yearDay, yearDays(y)
			}
			fromStart, fromEnd := (i-1)/7+1, (n-i)/7+1
			if !p.nth[wd].has(fromStart, fromStart+fromEnd-1) {
				return false
			}
		}
	}
	if p.weekNos.used {
		// A week belongs to the year that has its fourth day, and December 28
		// is always in the last one.
		first := func(day int) int { return day - mod(int(weekday(day)-p.weekStart), 7) }
		fourth := first(day) + 3
		wy, _, _ := civil(fourth)
		week := (fourth-dayNumber(wy, time.January, 1))/7 + 1
		last := (first(dayNumber(wy, time.December, 28))+3-dayNumber(wy, time.January, 1))/7 + 1
		if !p.weekNos.has(week, last) {
			return false
		}
	}
	return true
}

// newUncounted returns p with its count replaced by the instant of its last
// occurrence, or nil if it has none. Occurrences can only be counted from the
// start, but afterwards a search can begin anywhere.
func (p *plan) newUncounted() *plan {
	var last time.Time
	p.each(nil, func(t time.Time) bool {
		last = t
		return true
	})
	if last.IsZero() {
		return nil
	}
	q := *p
	q.count = 0
	q.end(last)
	return &q
}

// end sets the last instant at which p may have an occurrence.
func (p *plan) end(last time.Time) {
	p.until = last
	// This compares days with an instant, so leave a day for clock changes.
	p.lastDay = min(maxDay, DateOf(last.In(p.start.Location())).days+1)
}

// each calls yield for the occurrences of the rule after the instant after, in
// order, until yield returns false. A nil after means from the start.
//
// It always ends. The Gregorian calendar repeats after 400 years, so once a
// rule has found nothing for as many intervals as its unit has in 400 years, it
// never will. Rules of less than a day end after 400 years without an
// occurrence.
func (p *plan) each(after *time.Time, yield func(time.Time) bool) {
	if after != nil && p.count > 0 {
		if p = p.uncounted(); p == nil {
			return
		}
	}
	w := walk{plan: p, yield: yield, fromDay: p.startDay, fromSec: p.startSec}
	if after != nil {
		w.after, w.skip = *after, true
		t := after.In(p.start.Location())
		// In the second pass of a repeated hour all wall times up to the end
		// of the first pass are over.
		day, tod := wallOf(t)
		if first, _ := t.ZoneBounds(); !first.IsZero() && resolve(day, tod, t.Location()).Before(t) {
			day, tod = wallOf(first.Add(-1))
		}
		if day >= w.fromDay {
			w.fromDay, w.fromSec = day, int(tod/time.Second)
		}
	}
	if w.fromDay > p.lastDay {
		return
	}
	if p.freq >= Daily {
		w.days()
	} else {
		w.clock()
	}
}

// walk is one enumeration of a plan.
type walk struct {
	*plan
	yield            func(time.Time) bool
	after            time.Time
	skip             bool // Only instants after after are wanted.
	fromDay, fromSec int  // Earlier wall times need no attention.
	last             time.Time
	counted          int
}

// emit handles an occurrence at a wall time and reports whether to go on.
func (w *walk) emit(day, sec int) bool {
	if day < w.fromDay || day == w.fromDay && sec < w.fromSec {
		return true
	}
	if day > w.lastDay {
		return false
	}
	t := w.start
	if day != w.startDay || sec != w.startSec {
		t = resolve(day, time.Duration(sec)*time.Second, w.start.Location())
		// The start may be in the second pass of a repeated hour.
		if !t.After(w.start) {
			return true
		}
	}
	// Several wall times skipped by a forward clock change are one occurrence.
	if !w.last.IsZero() && !t.After(w.last) {
		return true
	}
	if !w.until.IsZero() && t.After(w.until) {
		return false
	}
	w.last = t
	w.counted++
	if (!w.skip || t.After(w.after)) && !w.yield(t) {
		return false
	}
	return w.count == 0 || w.counted < w.count
}

// days enumerates rules of a day or longer. The occurrences in an interval are
// the product of its matching days and the times of day, both sorted, so the
// nth one is found without listing them.
func (w *walk) days() {
	y0, m0, _ := civil(w.startDay)
	week0 := w.startDay - mod(int(weekday(w.startDay)-w.weekStart), 7)
	first, cycle := 0, eraDays // The number of the first interval to look at.
	switch y, m, _ := civil(w.fromDay); w.freq {
	case Yearly:
		first, cycle = y-y0, eraYears
	case Monthly:
		first, cycle = (y-y0)*12+int(m-m0), eraMonths
	case Weekly:
		first, cycle = (w.fromDay-week0)/7, eraWeeks
	default:
		first = w.fromDay - w.startDay
	}
	// Intervals that are n apart look alike again after a part of the cycle.
	cycle /= gcd(cycle, w.interval)
	minutes, seconds := len(w.minutes), len(w.seconds)
	times := len(w.hours) * minutes * seconds
	var days, picks []int
	for i, idle := first/w.interval, 0; idle < cycle; i++ {
		var lo, hi int
		// The units since year 1 stay below the days, so this product fits
		// for the first interval that is out of range.
		switch step := int64(i) * int64(w.interval); {
		case step > maxDay:
			return
		case w.freq == Yearly:
			y := y0 + int(step)
			lo, hi = dayNumber(y, time.January, 1), dayNumber(y+1, time.January, 1)
		case w.freq == Monthly:
			lo = dayNumber(y0, m0, 1)
			lo, hi = addMonths(lo, int(step)), addMonths(lo, int(step)+1)
		case w.freq == Weekly:
			lo = week0 + 7*int(step)
			hi = lo + 7
		default:
			lo = w.startDay + int(step)
			hi = lo + 1
		}
		if lo > w.lastDay {
			return
		}
		days = days[:0]
		for day := lo; day < hi; day++ {
			if w.matches(day) {
				days = append(days, day)
			}
		}
		n := len(days) * times
		wall := func(k int) (day, sec int) {
			t := k % times
			return days[k/times], w.hours[t/seconds/minutes]*3600 + w.minutes[t/seconds%minutes]*60 + w.seconds[t%seconds]
		}
		idle++
		if len(w.setPos) == 0 {
			if n > 0 {
				idle = 0
			}
			from := sort.Search(n, func(k int) bool {
				day, sec := wall(k)
				return day > w.fromDay || day == w.fromDay && sec >= w.fromSec
			})
			for k := from; k < n; k++ {
				if !w.emit(wall(k)) {
					return
				}
			}
			continue
		}
		picks = pick(picks[:0], w.setPos, n)
		for _, k := range picks {
			idle = 0
			if !w.emit(wall(k)) {
				return
			}
		}
	}
}

// pick appends the indexes below n that the BYSETPOS values select, sorted.
func pick(out, setPos []int, n int) []int {
	for _, pos := range setPos {
		k := pos - 1
		if pos < 0 {
			k = n + pos
		}
		if k >= 0 && k < n {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// clock enumerates rules of less than a day on the clock of the location.
func (w *walk) clock() {
	unit := map[Freq]int64{Hourly: 3600, Minutely: 60, Secondly: 1}[w.freq]
	perDay := daySeconds / unit
	interval := int64(w.interval)

	// Each interval holds the same occurrences, as seconds from its start.
	offsets := []int{0}
	switch w.freq {
	case Hourly:
		offsets = nil
		for _, m := range w.minutes {
			for _, s := range w.seconds {
				offsets = append(offsets, m*60+s)
			}
		}
	case Minutely:
		offsets = w.seconds
	}
	if len(w.setPos) > 0 {
		var picked []int
		for _, k := range pick(nil, w.setPos, len(offsets)) {
			picked = append(picked, offsets[k])
		}
		offsets = picked
	}

	start := (int64(w.startDay)*daySeconds + int64(w.startSec)) / unit
	if len(offsets) == 0 || !w.reachable(start, unit) {
		return
	}
	// align returns the first interval at or after unit number n.
	align := func(n int64) int64 {
		return start + (n-start+interval-1)/interval*interval
	}
	at := start
	if from := int64(w.fromDay)*daySeconds + int64(w.fromSec); from/unit > start {
		at = start + (from/unit-start)/interval*interval
	}
	day, matched := -1, false
	idleSince := at / perDay
	for {
		d := at / perDay
		if d > int64(w.lastDay) || d-idleSince > eraDays {
			return
		}
		if int(d) != day {
			day, matched = int(d), w.matches(int(d))
		}
		if !matched {
			at = align((d + 1) * perDay)
			continue
		}
		// Leave out the rest of an hour or minute that does not match.
		sec := at * unit
		if w.hourSet != 0 && w.hourSet>>(sec/3600%24)&1 == 0 {
			at = align((sec/3600 + 1) * 3600 / unit)
			continue
		}
		if unit < 3600 && w.minuteSet != 0 && w.minuteSet>>(sec/60%60)&1 == 0 {
			at = align((sec/60 + 1) * 60 / unit)
			continue
		}
		if unit == 1 && w.secSet != 0 && w.secSet>>(sec%60)&1 == 0 {
			at += interval
			continue
		}
		for _, o := range offsets {
			if !w.emit(day, int(sec%daySeconds)+o) {
				return
			}
		}
		idleSince = d
		at += interval
	}
}

// reachable reports whether the interval ever leads from the start to a time
// of day that passes the restrictions, whatever the day. Without this check a
// rule such as every second minute, but only odd ones, would be tried at each
// of its minutes.
func (w *walk) reachable(start, unit int64) bool {
	perDay := daySeconds / unit
	step := gcd(int64(w.interval), perDay)
	for at := start % step; at < perDay; at += step {
		sec := at * unit
		if (w.hourSet == 0 || w.hourSet>>(sec/3600)&1 != 0) &&
			(unit == 3600 || w.minuteSet == 0 || w.minuteSet>>(sec/60%60)&1 != 0) &&
			(unit != 1 || w.secSet == 0 || w.secSet>>(sec%60)&1 != 0) {
			return true
		}
	}
	return false
}
