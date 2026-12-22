package dial

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Limits on recurrence rules and sets, which may come from users.
const (
	// MaxRuleText is the longest rule in bytes that [ParseRule] accepts.
	MaxRuleText = 8 << 10
	// MaxSetText is the longest set in bytes that [ParseSet] accepts.
	MaxSetText = 64 << 10
	// MaxCount is the largest COUNT of a rule. A rule with a COUNT has to be
	// enumerated from its start once, so this bounds the cost of the first
	// search in a [Series].
	MaxCount = 100_000
	// MaxInterval is the largest INTERVAL of a rule.
	MaxInterval = 100_000_000
)

// Rule is a recurrence rule, the RRULE of RFC 5545. Every part of that
// grammar is supported. A Rule is plain data: nothing is checked until
// [Rule.Validate], [Rule.Series] or [Set.Series], and a parsed Rule is valid.
//
// The By fields either restrict the occurrences or add to them, depending on
// Freq; see section 3.3.10 of the RFC. Those left empty are taken from the
// start of the series: a Monthly rule without any runs on the start's day of
// the month.
type Rule struct {
	// Freq is the unit of repetition. It is required.
	Freq Freq
	// Interval repeats every so many units. 0 means 1.
	Interval int
	// Count ends the rule after so many occurrences. 0 means no limit.
	Count int
	// Until ends the rule at an instant or date, inclusive. The zero Until
	// means no limit. Count and Until exclude each other.
	Until Until
	// ByMonth lists months.
	ByMonth []time.Month
	// ByWeekNo lists week numbers of the year, 1 to 53, or -1 to -53 counted
	// from the last week. Only Yearly rules may have it. A day belongs to the
	// year of its date, so December 30 can be in week 1.
	ByWeekNo []int
	// ByYearDay lists days of the year, 1 to 366, or -1 to -366 counted from
	// December 31. Daily, Weekly and Monthly rules may not have it.
	ByYearDay []int
	// ByMonthDay lists days of the month, 1 to 31, or -1 to -31 counted from
	// the last day. Weekly rules may not have it.
	ByMonthDay []int
	// ByDay lists days of the week, built by [OnDays] and [Nth].
	ByDay []WeekdayNum
	// ByHour lists hours, 0 to 23.
	ByHour []int
	// ByMinute lists minutes, 0 to 59.
	ByMinute []int
	// BySecond lists seconds, 0 to 60. 60, a leap second, counts as 59.
	BySecond []int
	// BySetPos keeps only the nth of the occurrences within each interval, 1
	// to 366, or -1 to -366 counted from the last. It needs another By field.
	BySetPos []int
	// WeekStart is the first day of the week, which matters for Weekly rules
	// with an Interval and for ByWeekNo. Nil means Monday.
	WeekStart *time.Weekday
}

// WeekdayNum is an entry of [Rule.ByDay]: every such day of the week if N is
// 0, or only the Nth one of the month or year, counted from the end if N is
// negative.
type WeekdayNum struct {
	N   int
	Day time.Weekday
}

// OnDays returns the entries for every one of the given days of the week.
func OnDays(days ...time.Weekday) []WeekdayNum {
	out := make([]WeekdayNum, len(days))
	for i, d := range days {
		out[i].Day = d
	}
	return out
}

// Nth returns the entry for the nth day of that kind in the month, or in the
// year for a [Yearly] rule without ByMonth. Nth(1, time.Monday) is the first
// Monday and Nth(-1, time.Friday) the last Friday. Only Monthly and Yearly
// rules may have it.
func Nth(n int, day time.Weekday) WeekdayNum { return WeekdayNum{n, day} }

// Until is the end of a rule: an instant or a date. The zero value is no end.
type Until struct {
	form untilForm
	wall int64 // Seconds since the start of year 1, as written.
}

type untilForm uint8

const (
	noUntil    untilForm = iota
	untilDate            // 20261224
	untilLocal           // 20261224T090000
	untilUTC             // 20261224T080000Z
)

// UntilTime returns the end at the instant t, inclusive, to the second.
func UntilTime(t time.Time) Until {
	day, tod := wallOf(t.UTC())
	return Until{untilUTC, int64(day)*daySeconds + int64(tod/time.Second)}
}

// UntilDate returns the end with the date d in the location of the series. The
// whole of d is included, also if the series has a time of day.
func UntilDate(d Date) Until { return Until{untilDate, int64(d.days) * daySeconds} }

// IsZero reports whether u is the zero Until, which is no end.
func (u Until) IsZero() bool { return u == Until{} }

// last returns the last instant that u includes for a series in loc.
func (u Until) last(loc *time.Location) time.Time {
	day, sec := int(floorDiv(u.wall, daySeconds)), mod(u.wall, daySeconds)
	switch u.form {
	case untilDate:
		return resolve(day+1, 0, loc).Add(-1)
	case untilLocal:
		return resolve(day, time.Duration(sec)*time.Second, loc)
	}
	return resolve(day, time.Duration(sec)*time.Second, time.UTC)
}

// String returns u as in RFC 5545, such as 20261224T080000Z.
func (u Until) String() string {
	switch u.form {
	case noUntil:
		return ""
	case untilDate:
		return formatDate(int(u.wall / daySeconds))
	case untilLocal:
		return formatWall(u.wall)
	}
	return formatWall(u.wall) + "Z"
}

func formatDate(day int) string {
	y, m, d := civil(day)
	return fmt.Sprintf("%04d%02d%02d", y, int(m), d)
}

// formatWall formats seconds since the start of year 1.
func formatWall(wall int64) string {
	sec := mod(wall, daySeconds)
	return fmt.Sprintf("%sT%02d%02d%02d", formatDate(int(floorDiv(wall, daySeconds))), sec/3600, sec/60%60, sec%60)
}

// parseWall parses the DATE and DATE-TIME forms of RFC 5545 into seconds
// since the start of year 1.
func parseWall(s string) (int64, untilForm, bool) {
	if len(s) != 8 && len(s) != 15 && (len(s) != 16 || s[15] != 'Z') {
		return 0, noUntil, false
	}
	ymd, ok := digits(s[:8])
	d, err := NewDate(ymd/10000, time.Month(ymd/100%100), ymd%100)
	if !ok || err != nil {
		return 0, noUntil, false
	}
	wall := int64(d.days) * daySeconds
	if len(s) == 8 {
		return wall, untilDate, true
	}
	hms, ok := digits(s[9:15])
	h, m, sec := hms/10000, hms/100%100, hms%100
	if !ok || s[8] != 'T' || h > 23 || m > 59 || sec > 60 {
		return 0, noUntil, false
	}
	wall += int64(h*3600 + m*60 + min(sec, 59))
	if len(s) == 16 {
		return wall, untilUTC, true
	}
	return wall, untilLocal, true
}

func ruleError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRule, fmt.Sprintf(format, args...))
}

// Validate reports the first violation of RFC 5545 or of the limits of this
// package as an error matching [ErrRule].
func (r Rule) Validate() error {
	if r.Freq < Secondly || r.Freq > Yearly {
		return ruleError("FREQ is missing or unknown")
	}
	if r.Interval < 0 || r.Interval > MaxInterval {
		return ruleError("INTERVAL %d is outside 1 to %d", r.Interval, MaxInterval)
	}
	if r.Count < 0 || r.Count > MaxCount {
		return ruleError("COUNT %d is outside 1 to %d", r.Count, MaxCount)
	}
	if !r.Until.IsZero() {
		if r.Count > 0 {
			return ruleError("COUNT and UNTIL exclude each other")
		}
		if r.Until.wall < 0 || r.Until.wall >= (maxDay+1)*daySeconds {
			return ruleError("UNTIL is outside the years 1 to 9999")
		}
	}
	for _, p := range []struct {
		name     string
		values   []int
		min, max int
		signed   bool
	}{
		{"BYWEEKNO", r.ByWeekNo, 1, 53, true},
		{"BYYEARDAY", r.ByYearDay, 1, 366, true},
		{"BYMONTHDAY", r.ByMonthDay, 1, 31, true},
		{"BYHOUR", r.ByHour, 0, 23, false},
		{"BYMINUTE", r.ByMinute, 0, 59, false},
		{"BYSECOND", r.BySecond, 0, 60, false},
		{"BYSETPOS", r.BySetPos, 1, 366, true},
	} {
		for _, v := range p.values {
			if n := max(v, -v); (v < 0 && !p.signed) || n < p.min || n > p.max {
				return ruleError("%s does not allow %d", p.name, v)
			}
		}
	}
	for _, m := range r.ByMonth {
		if m < time.January || m > time.December {
			return ruleError("BYMONTH does not allow %d", int(m))
		}
	}
	ordinal := false
	for _, d := range r.ByDay {
		if d.Day < time.Sunday || d.Day > time.Saturday || d.N < -53 || d.N > 53 {
			return ruleError("BYDAY does not allow number %d of weekday %d", d.N, int(d.Day))
		}
		ordinal = ordinal || d.N != 0
	}
	if r.WeekStart != nil && (*r.WeekStart < time.Sunday || *r.WeekStart > time.Saturday) {
		return ruleError("WKST does not allow weekday %d", int(*r.WeekStart))
	}
	switch {
	case ordinal && r.Freq != Monthly && r.Freq != Yearly:
		return ruleError("BYDAY with a number needs FREQ=MONTHLY or YEARLY")
	case ordinal && len(r.ByWeekNo) > 0:
		return ruleError("BYDAY with a number excludes BYWEEKNO")
	case len(r.ByWeekNo) > 0 && r.Freq != Yearly:
		return ruleError("BYWEEKNO needs FREQ=YEARLY")
	case len(r.ByYearDay) > 0 && (r.Freq == Daily || r.Freq == Weekly || r.Freq == Monthly):
		return ruleError("BYYEARDAY excludes FREQ=%v", r.Freq)
	case len(r.ByMonthDay) > 0 && r.Freq == Weekly:
		return ruleError("BYMONTHDAY excludes FREQ=WEEKLY")
	case len(r.BySetPos) > 0 && len(r.ByMonth)+len(r.ByWeekNo)+len(r.ByYearDay)+len(r.ByMonthDay)+
		len(r.ByDay)+len(r.ByHour)+len(r.ByMinute)+len(r.BySecond) == 0:
		return ruleError("BYSETPOS needs another BY part")
	}
	return nil
}

var weekdayNames = [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// ParseRule parses the value of an RRULE property, such as
//
//	FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1
//
// without the property name. Parts may be in any order and letter case. A
// malformed rule gives [ErrRule], and a part that RFC 5545 does not define,
// such as RSCALE, gives [ErrUnsupported]; nothing is ignored.
func ParseRule(s string) (*Rule, error) {
	if len(s) > MaxRuleText {
		return nil, ruleError("the text is longer than %d bytes", MaxRuleText)
	}
	s, ok := upper(s)
	if !ok {
		return nil, ruleError("the text is not ASCII")
	}
	r := &Rule{}
	seen := make(map[string]bool)
	for part := range strings.SplitSeq(s, ";") {
		name, value, ok := strings.Cut(part, "=")
		if !ok || value == "" {
			return nil, ruleError("%s, expected NAME=VALUE", quote(part))
		}
		if seen[name] {
			return nil, ruleError("%s appears twice", quote(name))
		}
		seen[name] = true
		if err := r.parsePart(name, value); err != nil {
			return nil, err
		}
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return r, nil
}

// upper converts ASCII text to upper case and reports whether it is ASCII.
// Unicode case mapping would turn some other letters into ASCII ones.
func upper(s string) (string, bool) {
	if strings.ContainsFunc(s, func(r rune) bool { return r > 0x7e || r < 0x20 && r != '\t' }) {
		return "", false
	}
	return strings.ToUpper(s), true
}

func (r *Rule) parsePart(name, value string) error {
	bad := func() error { return ruleError("%s=%s", name, quote(value)) }
	ok := true
	switch name {
	case "FREQ":
		i := slices.Index(freqNames[:], value)
		if i < 0 {
			return bad()
		}
		r.Freq = Freq(i)
	case "INTERVAL", "COUNT":
		n, valid := digits(value)
		if !valid || len(value) > 9 || n == 0 {
			return bad()
		}
		if name == "COUNT" {
			r.Count = n
		} else {
			r.Interval = n
		}
	case "UNTIL":
		r.Until.wall, r.Until.form, ok = parseWall(value)
	case "WKST":
		i := slices.Index(weekdayNames[:], value)
		if i < 0 {
			return bad()
		}
		r.WeekStart = new(time.Weekday(i))
	case "BYDAY":
		for v := range strings.SplitSeq(value, ",") {
			i := max(len(v)-2, 0)
			day, n := slices.Index(weekdayNames[:], v[i:]), 0
			if i > 0 {
				if n, ok = number(v[:i], 2, true); n == 0 {
					ok = false
				}
			}
			if day < 0 || !ok {
				return bad()
			}
			r.ByDay = append(r.ByDay, WeekdayNum{n, time.Weekday(day)})
		}
	case "BYMONTH":
		for v := range strings.SplitSeq(value, ",") {
			n, valid := number(v, 2, false)
			if !valid {
				return bad()
			}
			r.ByMonth = append(r.ByMonth, time.Month(n))
		}
	case "BYWEEKNO":
		r.ByWeekNo, ok = numbers(value, 2, true)
	case "BYYEARDAY":
		r.ByYearDay, ok = numbers(value, 3, true)
	case "BYMONTHDAY":
		r.ByMonthDay, ok = numbers(value, 2, true)
	case "BYHOUR":
		r.ByHour, ok = numbers(value, 2, false)
	case "BYMINUTE":
		r.ByMinute, ok = numbers(value, 2, false)
	case "BYSECOND":
		r.BySecond, ok = numbers(value, 2, false)
	case "BYSETPOS":
		r.BySetPos, ok = numbers(value, 3, true)
	default:
		return fmt.Errorf("%w: rule part %s", ErrUnsupported, quote(name))
	}
	if !ok {
		return bad()
	}
	return nil
}

func number(s string, width int, signed bool) (int, bool) {
	sign := 1
	if signed && s != "" && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	n, ok := digits(s)
	return sign * n, ok && len(s) <= width
}

func numbers(s string, width int, signed bool) ([]int, bool) {
	var out []int
	for v := range strings.SplitSeq(s, ",") {
		n, ok := number(v, width, signed)
		if !ok {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// String returns r as the value of an RRULE property, which [ParseRule]
// parses back if r is valid.
func (r Rule) String() string {
	var b strings.Builder
	b.WriteString("FREQ=" + r.Freq.String())
	if r.Interval > 1 {
		b.WriteString(";INTERVAL=" + strconv.Itoa(r.Interval))
	}
	if r.Count > 0 {
		b.WriteString(";COUNT=" + strconv.Itoa(r.Count))
	}
	if !r.Until.IsZero() {
		b.WriteString(";UNTIL=" + r.Until.String())
	}
	writeList(&b, "BYMONTH", r.ByMonth, func(m time.Month) string { return strconv.Itoa(int(m)) })
	writeList(&b, "BYWEEKNO", r.ByWeekNo, strconv.Itoa)
	writeList(&b, "BYYEARDAY", r.ByYearDay, strconv.Itoa)
	writeList(&b, "BYMONTHDAY", r.ByMonthDay, strconv.Itoa)
	writeList(&b, "BYDAY", r.ByDay, func(d WeekdayNum) string {
		if d.N == 0 {
			return weekdayName(d.Day)
		}
		return strconv.Itoa(d.N) + weekdayName(d.Day)
	})
	writeList(&b, "BYHOUR", r.ByHour, strconv.Itoa)
	writeList(&b, "BYMINUTE", r.ByMinute, strconv.Itoa)
	writeList(&b, "BYSECOND", r.BySecond, strconv.Itoa)
	writeList(&b, "BYSETPOS", r.BySetPos, strconv.Itoa)
	if r.WeekStart != nil {
		b.WriteString(";WKST=" + weekdayName(*r.WeekStart))
	}
	return b.String()
}

func weekdayName(d time.Weekday) string {
	if d < time.Sunday || d > time.Saturday {
		return "??"
	}
	return weekdayNames[d]
}

func writeList[T any](b *strings.Builder, name string, values []T, format func(T) string) {
	for i, v := range values {
		if i == 0 {
			b.WriteString(";" + name + "=")
		} else {
			b.WriteByte(',')
		}
		b.WriteString(format(v))
	}
}

// MarshalText encodes r like [Rule.String]. It fails if r is not valid.
func (r Rule) MarshalText() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return []byte(r.String()), nil
}

// UnmarshalText decodes the form accepted by [ParseRule]. On error r is
// unchanged.
func (r *Rule) UnmarshalText(text []byte) error {
	v, err := ParseRule(string(text))
	if err == nil {
		*r = *v
	}
	return err
}

// Series returns the occurrences of r from start on; it is short for a [Set]
// with only these two.
func (r Rule) Series(start time.Time) (*Series, error) {
	return Set{Start: start, Rule: &r}.Series()
}
