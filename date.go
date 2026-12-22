package dial

import (
	"database/sql/driver"
	"fmt"
	"time"
)

// Date is a day of the Gregorian calendar without a time of day or a time
// zone, such as a birthday, a due date or a public holiday. Dates compare with
// == and can be map keys. The zero value is January 1 of year 1, the date of
// the zero [time.Time]; see [Date.IsZero].
//
// NewDate, ParseDate and the decoding methods accept the years 1 to 9999.
// Arithmetic is not checked, like that of time.Time: a result outside those
// years is still a correct date, but encoding it fails with [ErrDate].
type Date struct{ days int }

// NewDate returns the date with the given year, month and day. Unlike
// [time.Date] it does not normalize: February 30 is an error.
func NewDate(year int, month time.Month, day int) (Date, error) {
	if year < 1 || year > 9999 || month < time.January || month > time.December ||
		day < 1 || day > monthDays(year, month) {
		return Date{}, fmt.Errorf("%w: year %d, month %d, day %d", ErrDate, year, int(month), day)
	}
	return Date{dayNumber(year, month, day)}, nil
}

// ParseDate parses a date in the form 2026-12-24.
func ParseDate(s string) (Date, error) {
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		y, ok1 := digits(s[:4])
		m, ok2 := digits(s[5:7])
		d, ok3 := digits(s[8:])
		if ok1 && ok2 && ok3 {
			if date, err := NewDate(y, time.Month(m), d); err == nil {
				return date, nil
			}
		}
	}
	return Date{}, fmt.Errorf("%w: %s, expected a date such as 2026-12-24", ErrDate, quote(s))
}

// MustDate is like [ParseDate] but panics if s is not a valid date. Use it for
// constants, not for input.
func MustDate(s string) Date {
	d, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}

// digits parses a string of ASCII digits, too short to overflow.
func digits(s string) (int, bool) {
	n := 0
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, s != ""
}

// DateOf returns the date of t in the location of t. Use DateOf(t.In(loc)) for
// the date somewhere else.
func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	return Date{dayNumber(y, m, d)}
}

// Date returns the year, month and day of d.
func (d Date) Date() (year int, month time.Month, day int) { return civil(d.days) }

// Year returns the year of d.
func (d Date) Year() int { y, _, _ := civil(d.days); return y }

// Month returns the month of d.
func (d Date) Month() time.Month { _, m, _ := civil(d.days); return m }

// Day returns the day of the month of d.
func (d Date) Day() int { _, _, n := civil(d.days); return n }

// Weekday returns the day of the week of d.
func (d Date) Weekday() time.Weekday { return weekday(d.days) }

// YearDay returns the day of the year of d, from 1 to 366.
func (d Date) YearDay() int { return d.days - dayNumber(d.Year(), time.January, 1) + 1 }

// IsZero reports whether d is the zero Date, January 1 of year 1.
func (d Date) IsZero() bool { return d == Date{} }

// AddDays returns the date n days after d, or before it if n is negative.
func (d Date) AddDays(n int) Date { return Date{d.days + n} }

// AddMonths returns the date n months after d. If that month is shorter, the
// result is its last day: a month after January 31 is February 28 or 29.
// Repeating AddMonths therefore loses the 31st; use a [Cycle] for a sequence.
func (d Date) AddMonths(n int) Date { return Date{addMonths(d.days, n)} }

// AddYears returns the date n years after d. A year after February 29 is
// February 28.
func (d Date) AddYears(n int) Date { return Date{addMonths(d.days, 12*n)} }

// Sub returns the number of days from o to d, negative if d is earlier.
func (d Date) Sub(o Date) int { return d.days - o.days }

// Compare returns -1 if d is before o, 0 if they are equal and +1 if d is
// after o. It suits [slices.SortFunc].
func (d Date) Compare(o Date) int {
	switch {
	case d.days < o.days:
		return -1
	case d.days > o.days:
		return 1
	}
	return 0
}

// Before reports whether d is before o.
func (d Date) Before(o Date) bool { return d.days < o.days }

// After reports whether d is after o.
func (d Date) After(o Date) bool { return d.days > o.days }

// In returns the instant at which d begins in loc. That is midnight, or the
// clock change if it skips midnight. In panics if loc is nil, like [time.Date].
func (d Date) In(loc *time.Location) time.Time { return resolve(d.days, 0, loc) }

// At returns the instant of the clock time c on d in loc. A time skipped by a
// forward clock change gives the instant of the change, and a time repeated by
// a backward change its first pass. At panics if loc is nil.
func (d Date) At(c Clock, loc *time.Location) time.Time {
	return resolve(d.days, time.Duration(c)*time.Minute, loc)
}

func (d Date) valid() bool { return d.days >= 0 && d.days <= maxDay }

// String returns d in the form 2026-12-24.
func (d Date) String() string {
	y, m, n := civil(d.days)
	return fmt.Sprintf("%04d-%02d-%02d", y, int(m), n)
}

// MarshalText encodes d in the form 2026-12-24, which encoding/json uses for
// values and map keys. It fails outside the years 1 to 9999.
func (d Date) MarshalText() ([]byte, error) {
	if !d.valid() {
		return nil, fmt.Errorf("%w: year %d is outside 1 to 9999", ErrDate, d.Year())
	}
	return []byte(d.String()), nil
}

// UnmarshalText decodes the form 2026-12-24. On error d is unchanged.
func (d *Date) UnmarshalText(text []byte) error {
	v, err := ParseDate(string(text))
	if err == nil {
		*d = v
	}
	return err
}

// Value stores d as the text 2026-12-24, which SQL databases accept for a DATE
// column.
func (d Date) Value() (driver.Value, error) {
	text, err := d.MarshalText()
	if err != nil {
		return nil, err
	}
	return string(text), nil
}

// Scan reads a DATE column, which drivers return as a time.Time, whose own
// calendar date is taken as is, or as text in the form 2026-12-24. For a
// nullable column scan into a [database/sql.Null] of Date.
func (d *Date) Scan(src any) error {
	switch v := src.(type) {
	case time.Time:
		date := DateOf(v)
		if !date.valid() {
			return fmt.Errorf("%w: year %d is outside 1 to 9999", ErrDate, v.Year())
		}
		*d = date
		return nil
	case string:
		return d.UnmarshalText([]byte(v))
	case []byte:
		return d.UnmarshalText(v)
	case nil:
		return fmt.Errorf("%w: NULL, scan into sql.Null[dial.Date]", ErrDate)
	}
	return fmt.Errorf("%w: cannot scan %T", ErrDate, src)
}
