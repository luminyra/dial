package dial

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Set is a recurrence set of RFC 5545: a start, a rule, and dates added and
// removed by hand. It is plain data; [Set.Series] checks it and computes the
// occurrences.
type Set struct {
	// Start is DTSTART. Its location is the time zone of the rule, so that
	// occurrences keep their local time across clock changes. A fraction of
	// a second is dropped.
	//
	// Start is an occurrence only if the rule matches it, or if there is no
	// rule. The RFC leaves the other case undefined; add Start to RDates to
	// have it anyway.
	Start time.Time
	// AllDay makes the set one of dates, as DTSTART;VALUE=DATE does. Every
	// occurrence is then the beginning of a day in the location of Start, and
	// the ByHour, ByMinute and BySecond of the rule are ignored as the RFC
	// requires. Use [DateOf] to get the dates.
	AllDay bool
	// Rule is the RRULE. Nil means that Start and RDates are the only
	// occurrences.
	Rule *Rule
	// RDates are occurrences to add. They may be before Start.
	RDates []time.Time
	// ExDates are occurrences to remove, whether they come from the rule or
	// from RDates. One that matches no occurrence has no effect. They do not
	// extend a rule with a Count: a removed occurrence has been counted.
	ExDates []time.Time
}

func setError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrSet, fmt.Sprintf(format, args...))
}

// ParseSet parses a set from iCalendar lines, such as
//
//	DTSTART;TZID=America/New_York:20260131T090000
//	RRULE:FREQ=MONTHLY;BYMONTHDAY=-1
//	EXDATE;TZID=America/New_York:20260630T090000
//
// DTSTART is required and may appear once, RRULE once, and RDATE and EXDATE any
// number of times, in any order. Lines end in LF or CRLF and may be folded.
//
// A time zone comes from TZID, which must be a name that [time.LoadLocation]
// knows, or from the suffix Z. Times without either, and dates, are taken in
// loc. If loc is nil such a time is an error, and dates are taken in UTC.
//
// Malformed input gives [ErrSet] or [ErrRule]. Anything that this package does
// not implement, such as EXRULE, RDATE periods and other properties, gives
// [ErrUnsupported].
func ParseSet(text string, loc *time.Location) (Set, error) {
	if len(text) > MaxSetText {
		return Set{}, setError("the text is longer than %d bytes", MaxSetText)
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.NewReplacer("\n ", "", "\n\t", "").Replace(text)
	p := setParser{loc: loc, zones: make(map[string]*time.Location)}
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			continue
		}
		if err := p.line(line); err != nil {
			return Set{}, err
		}
	}
	if p.set.Start.IsZero() {
		return Set{}, setError("DTSTART is missing")
	}
	if p.mixed || p.dates && !p.set.AllDay || p.times && p.set.AllDay {
		return Set{}, setError("DTSTART, RDATE and EXDATE must all be dates or all be times")
	}
	return p.set, nil
}

type setParser struct {
	loc          *time.Location
	zones        map[string]*time.Location // Loaded once each: it reads a file.
	set          Set
	dates, times bool // What RDATE and EXDATE hold.
	mixed        bool
}

func (p *setParser) line(line string) error {
	head, value, ok := strings.Cut(line, ":")
	if !ok {
		return setError("%s, expected NAME:VALUE", quote(line))
	}
	name, params, _ := strings.Cut(head, ";")
	name, ok = upper(name)
	if !ok {
		return setError("%s is not a property name", quote(name))
	}
	switch name {
	case "RRULE":
		if params != "" {
			return fmt.Errorf("%w: RRULE parameter %s", ErrUnsupported, quote(params))
		}
		if p.set.Rule != nil {
			return setError("RRULE appears twice")
		}
		var err error
		p.set.Rule, err = ParseRule(value)
		return err
	case "DTSTART":
		if !p.set.Start.IsZero() {
			return setError("DTSTART appears twice")
		}
		if strings.Contains(value, ",") {
			return setError("DTSTART has several values")
		}
		times, allDay, err := p.values(name, params, value)
		if err == nil {
			p.set.Start, p.set.AllDay = times[0], allDay
		}
		return err
	case "RDATE", "EXDATE":
		times, dates, err := p.values(name, params, value)
		if err != nil {
			return err
		}
		p.dates = p.dates || dates
		p.times = p.times || !dates
		p.mixed = p.dates && p.times
		if name == "RDATE" {
			p.set.RDates = append(p.set.RDates, times...)
		} else {
			p.set.ExDates = append(p.set.ExDates, times...)
		}
		return nil
	}
	return fmt.Errorf("%w: property %s", ErrUnsupported, quote(name))
}

// values parses a comma-separated list of dates or times and reports whether
// they are dates.
func (p *setParser) values(name, params, value string) ([]time.Time, bool, error) {
	var zone *time.Location
	dates, typed := false, false
	for params != "" {
		var param string
		param, params, _ = strings.Cut(params, ";")
		key, v, _ := strings.Cut(param, "=")
		switch key, _ = upper(key); key {
		case "TZID":
			v = strings.TrimSuffix(strings.TrimPrefix(v, `"`), `"`)
			var err error
			if zone, err = p.zone(v); err != nil {
				return nil, false, err
			}
		case "VALUE":
			typed = true
			switch v, _ = upper(v); v {
			case "DATE":
				dates = true
			case "DATE-TIME":
			default:
				return nil, false, fmt.Errorf("%w: %s of type %s", ErrUnsupported, name, quote(v))
			}
		default:
			return nil, false, fmt.Errorf("%w: %s parameter %s", ErrUnsupported, name, quote(key))
		}
	}
	if dates && zone != nil {
		return nil, false, setError("%s of type DATE has a TZID", name)
	}
	var out []time.Time
	for v := range strings.SplitSeq(value, ",") {
		wall, form, ok := parseWall(v)
		if !ok {
			return nil, false, setError("%s value %s", name, quote(v))
		}
		loc := zone
		switch {
		case (form == untilDate) != dates:
			hint := ""
			if !typed {
				hint = ", a date needs VALUE=DATE"
			}
			return nil, false, setError("%s value %s does not have the declared type%s", name, quote(v), hint)
		case form == untilUTC && zone != nil:
			return nil, false, setError("%s value %s is in UTC but has a TZID", name, quote(v))
		case form == untilUTC || dates && p.loc == nil:
			loc = time.UTC
		case zone == nil:
			if loc = p.loc; loc == nil {
				return nil, false, setError("%s value %s has no time zone", name, quote(v))
			}
		}
		day, sec := int(wall/daySeconds), wall%daySeconds
		out = append(out, resolve(day, time.Duration(sec)*time.Second, loc))
	}
	return out, dates, nil
}

func (p *setParser) zone(name string) (*time.Location, error) {
	if loc, ok := p.zones[name]; ok {
		return loc, nil
	}
	// LoadLocation gives "" and "Local" a meaning of its own.
	if name == "" || name == "Local" {
		return nil, setError("TZID %s is not a time zone name", quote(name))
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, setError("TZID %s is unknown", quote(name))
	}
	p.zones[name] = loc
	return loc, nil
}

// MarshalText encodes s in the form accepted by [ParseSet], with lines
// separated by LF; an iCalendar file wants CRLF and lines folded at 75 bytes.
// RDATE and EXDATE are written in UTC, which names the same instants.
//
// It fails if s is not valid, or if the location of Start has no name in the
// time zone database, as [time.Local] and [time.FixedZone] have none. An all-day
// set does not record its location.
func (s Set) MarshalText() ([]byte, error) {
	series, err := s.Series()
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	switch start, loc := series.start, series.loc; {
	case s.AllDay:
		b.WriteString("DTSTART;VALUE=DATE:" + formatDate(DateOf(start).days))
	case loc.String() == "UTC":
		b.WriteString("DTSTART:" + icalTime(start))
	default:
		name := loc.String()
		known, err := time.LoadLocation(name)
		if err != nil || name == "" || name == "Local" {
			return nil, setError("location %s has no name in the time zone database", quote(name))
		}
		// The second pass of a repeated hour has no local form, and a fixed
		// zone may carry the name of a real one.
		day, tod := wallOf(start)
		if !resolve(day, tod, known).Equal(start) {
			return nil, setError("the start %v cannot be written in local time", start)
		}
		fmt.Fprintf(&b, "DTSTART;TZID=%s:%s", name, strings.TrimSuffix(icalTime(start), "Z"))
	}
	if s.Rule != nil {
		b.WriteString("\nRRULE:" + s.Rule.String())
	}
	series.writeTimes(&b, "RDATE", s.RDates)
	series.writeTimes(&b, "EXDATE", s.ExDates)
	return []byte(b.String()), nil
}

// icalTime formats the wall time of t, with a Z that is right in UTC only.
func icalTime(t time.Time) string {
	day, tod := wallOf(t)
	return formatWall(int64(day)*daySeconds+int64(tod/time.Second)) + "Z"
}

func (s *Series) writeTimes(b *strings.Builder, name string, times []time.Time) {
	if s.allDay {
		name += ";VALUE=DATE"
	}
	writeSep := "\n" + name + ":"
	for _, t := range times {
		b.WriteString(writeSep)
		if s.allDay {
			b.WriteString(formatDate(DateOf(t.In(s.loc)).days))
		} else {
			b.WriteString(icalTime(t.UTC()))
		}
		writeSep = ","
	}
}

// UnmarshalText decodes the form accepted by [ParseSet] with a nil location.
// On error s is unchanged.
func (s *Set) UnmarshalText(text []byte) error {
	v, err := ParseSet(string(text), nil)
	if err == nil {
		*s = v
	}
	return err
}

// Series checks s and returns its occurrences. It copies everything it needs.
func (s Set) Series() (*Series, error) {
	if s.Start.IsZero() {
		return nil, setError("the start is missing")
	}
	x := &Series{loc: s.Start.Location(), allDay: s.AllDay}
	normalize := func(t time.Time) time.Time {
		if s.AllDay {
			return DateOf(t.In(x.loc)).In(x.loc)
		}
		return time.Unix(t.Unix(), 0).In(x.loc)
	}
	x.start = normalize(s.Start)
	for _, times := range [][]time.Time{{x.start}, s.RDates, s.ExDates} {
		for _, t := range times {
			// In UTC too, which is how MarshalText writes some of them.
			for _, y := range []int{t.In(x.loc).Year(), t.UTC().Year()} {
				if y < 1 || y > 9999 {
					return nil, setError("a time in year %d is outside 1 to 9999", y)
				}
			}
		}
	}
	for _, t := range s.RDates {
		x.dates = append(x.dates, normalize(t))
	}
	if s.Rule == nil {
		x.dates = append(x.dates, x.start)
	} else {
		if err := s.Rule.Validate(); err != nil {
			return nil, err
		}
		if s.AllDay && s.Rule.Freq < Daily {
			return nil, setError("an all-day set cannot repeat %v", s.Rule.Freq)
		}
		x.plan = newPlan(*s.Rule, x.start, s.AllDay)
	}
	x.removed = make(map[int64]struct{}, len(s.ExDates))
	for _, t := range s.ExDates {
		x.removed[normalize(t).Unix()] = struct{}{}
	}
	x.dates = slices.DeleteFunc(x.dates, x.isRemoved)
	slices.SortFunc(x.dates, time.Time.Compare)
	x.dates = slices.CompactFunc(x.dates, time.Time.Equal)
	return x, nil
}
