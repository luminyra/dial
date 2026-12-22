package dial

import "time"

// Calendar days are counted from January 1 of year 1, a Monday, in the
// proleptic Gregorian calendar, which is also the origin of time.Time.
const (
	daySeconds = 24 * 60 * 60
	unixDay    = 719162       // The day number of 1970-01-01.
	maxDay     = 3652058      // The day number of 9999-12-31.
	eraDays    = 400*365 + 97 // The Gregorian calendar repeats after 400 years,
	eraWeeks   = eraDays / 7  // which is a whole number of weeks.
	eraMonths  = 400 * 12
	eraYears   = 400
)

func floorDiv[T int | int64](a, b T) T {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

func mod[T int | int64](a, b T) T {
	if a %= b; a < 0 {
		a += b
	}
	return a
}

func gcd[T int | int64](a, b T) T {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func leap(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

func monthDays(y int, m time.Month) int {
	switch m {
	case time.February:
		if leap(y) {
			return 29
		}
		return 28
	case time.April, time.June, time.September, time.November:
		return 30
	}
	return 31
}

func yearDays(y int) int {
	if leap(y) {
		return 366
	}
	return 365
}

// dayNumber counts years from March, so that the leap day comes last.
func dayNumber(y int, m time.Month, d int) int {
	mp := int(m) - 3
	if m <= time.February {
		y--
		mp += 12
	}
	era := floorDiv(y, eraYears)
	yoe := y - era*eraYears
	return era*eraDays + yoe*365 + yoe/4 - yoe/100 + (153*mp+2)/5 + d - 1 - 306
}

// civil is the inverse of dayNumber.
func civil(day int) (int, time.Month, int) {
	day += 306
	era := floorDiv(day, eraDays)
	doe := day - era*eraDays
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	y := era*eraYears + yoe
	if mp >= 10 {
		return y + 1, time.Month(mp - 9), d
	}
	return y, time.Month(mp + 3), d
}

func weekday(day int) time.Weekday { return time.Weekday(mod(day+1, 7)) }

// addMonths moves a day by whole months, to the last day of a shorter month.
func addMonths(day, months int) int {
	y, m, d := civil(day)
	n := y*12 + int(m) - 1 + months
	y, m = floorDiv(n, 12), time.Month(mod(n, 12)+1)
	return dayNumber(y, m, min(d, monthDays(y, m)))
}

// wallOf returns the local date and time of day of t.
func wallOf(t time.Time) (day int, tod time.Duration) {
	y, m, d := t.Date()
	h, mi, s := t.Clock()
	tod = time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(s)*time.Second
	return dayNumber(y, m, d), tod + time.Duration(t.Nanosecond())
}

// resolve returns the first instant at which clocks in loc show the wall time
// tod on day or a later one. A wall time that a forward clock change skips
// resolves to that change, and one that a backward change repeats to its
// first pass.
func resolve(day int, tod time.Duration, loc *time.Location) time.Time {
	y, m, d := civil(day)
	sec, nsec := int(tod/time.Second), int(tod%time.Second)
	t := time.Date(y, m, d, 0, 0, sec, nsec, loc)
	if loc == time.UTC {
		return t
	}
	_, offset := t.Zone()
	want := int64(day-unixDay)*daySeconds + int64(sec)
	start, end := t.ZoneBounds()
	// Date moves a skipped wall time in either direction, into one of the
	// zone periods next to the change.
	switch wall := t.Unix() + int64(offset); {
	case wall < want:
		return end
	case wall > want:
		return start
	}
	if !start.IsZero() {
		// Date may have chosen the second pass of a repeated wall time.
		_, before := start.Add(-time.Second).Zone()
		if first := t.Add(time.Duration(offset-before) * time.Second); before > offset && first.Before(start) {
			return first
		}
	}
	return t
}
