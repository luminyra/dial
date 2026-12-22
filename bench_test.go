package dial

import (
	"testing"
	"time"
)

func BenchmarkCyclePeriodAt(b *testing.B) {
	c, err := NewCycle(time.Date(2020, 1, 31, 9, 30, 0, 0, zoneOf(b, "America/New_York")), 1, Monthly)
	if err != nil {
		b.Fatal(err)
	}
	at := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for b.Loop() {
		c.PeriodAt(at)
	}
}

func BenchmarkSeriesNext(b *testing.B) {
	start := time.Date(2020, 1, 1, 9, 0, 0, 0, zoneOf(b, "America/New_York"))
	at := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct{ name, rule string }{
		{"daily", "FREQ=DAILY"},
		{"weekdays", "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"},
		{"last-workday", "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1"},
		{"yearly", "FREQ=YEARLY;BYMONTH=11;BYDAY=4TH"},
		{"minutely", "FREQ=MINUTELY;INTERVAL=15"},
		{"count", "FREQ=DAILY;COUNT=5000"},
		{"never", "FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30"},
	} {
		s := mustSeries(b, start, c.rule)
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s.Next(at)
			}
		})
	}
}

func BenchmarkParseRule(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := ParseRule("FREQ=MONTHLY;INTERVAL=2;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCalendarAdd(b *testing.B) {
	var days Days
	for i := range 200 {
		days.Holidays = append(days.Holidays, MustDate("2020-01-01").AddDays(i*13))
	}
	c, err := NewCalendar(days)
	if err != nil {
		b.Fatal(err)
	}
	d := MustDate("2024-05-06")
	for b.Loop() {
		c.Add(d, 30)
	}
}

func BenchmarkWindowOpenUntil(b *testing.B) {
	w, err := NewWindow(MustSpan("22:00-07:00"), zoneOf(b, "Europe/Berlin"))
	if err != nil {
		b.Fatal(err)
	}
	at := time.Date(2026, 12, 24, 23, 0, 0, 0, time.UTC)
	for b.Loop() {
		w.OpenUntil(at)
	}
}

func BenchmarkHoursBetween(b *testing.B) {
	h, err := NewHours(Schedule{Week: MondayToFriday(MustSpan("09:00-18:00")), Location: zoneOf(b, "Europe/Berlin")})
	if err != nil {
		b.Fatal(err)
	}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for b.Loop() {
		h.Between(from, from.Add(30*24*time.Hour))
	}
}
