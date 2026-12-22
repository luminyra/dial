package dial

import (
	"testing"
	"time"
)

func FuzzParseDate(f *testing.F) {
	for _, s := range []string{"2026-12-24", "2024-02-29", "2023-02-29", "0000-00-00", "9999-12-31"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := ParseDate(s)
		_, std := time.Parse(time.DateOnly, s)
		if err == nil && (d.String() != s || std != nil) {
			t.Fatalf("%q parsed as %v; package time says %v", s, d, std)
		}
		if err != nil && std == nil && s[:4] != "0000" {
			t.Fatalf("%q: %v", s, err)
		}
	})
}

func FuzzParseSpan(f *testing.F) {
	for _, s := range []string{"22:00-07:00", "00:00-24:00", "24:00-00:00", "9:00-10:00"} {
		f.Add(s, int64(1_793_511_000))
	}
	loc := zoneOf(f, "America/New_York")
	f.Fuzz(func(t *testing.T, s string, unix int64) {
		span, err := ParseSpan(s)
		if err != nil {
			return
		}
		if span.String() != s {
			t.Fatalf("%q became %v", s, span)
		}
		w, err := NewWindow(span, loc)
		if err != nil {
			return
		}
		at := time.Unix(unix%(1<<33), 0)
		open := w.NextOpen(at)
		until := w.OpenUntil(open)
		if open.Before(at) || !w.Open(open) || !until.After(open) || w.Open(until) || !w.Open(until.Add(-1)) {
			t.Fatalf("%q at %v: open from %v to %v", s, at, open, until)
		}
	})
}

// FuzzParseRule checks that every rule survives a round trip, that enumerating
// it ends, and that occurrences come in order.
func FuzzParseRule(f *testing.F) {
	for _, s := range []string{
		"FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1",
		"FREQ=YEARLY;INTERVAL=4;BYMONTH=11;BYDAY=TU;BYMONTHDAY=2,3,4,5,6,7,8",
		"FREQ=YEARLY;BYWEEKNO=1,-1;WKST=SU;BYYEARDAY=1,-1",
		"FREQ=SECONDLY;INTERVAL=7;BYSECOND=1,60;BYMINUTE=3;BYHOUR=2;UNTIL=20270101T000000Z",
		"FREQ=DAILY;UNTIL=20261224;BYHOUR=1,2;BYMINUTE=30",
		"FREQ=HOURLY;COUNT=5;BYSETPOS=2;BYMINUTE=1,2,3",
		"FREQ=MINUTELY;INTERVAL=99999999;BYMONTH=2;BYMONTHDAY=29",
	} {
		f.Add(s, int64(1_793_511_000))
	}
	loc := zoneOf(f, "Europe/Berlin")
	f.Fuzz(func(t *testing.T, s string, unix int64) {
		r, err := ParseRule(s)
		if err != nil {
			return
		}
		again, err := ParseRule(r.String())
		if err != nil || again.String() != r.String() {
			t.Fatalf("%q became %v, then %v, %v", s, r, again, err)
		}
		start := time.Unix(unix%(1<<33), 0).In(loc)
		series, err := r.Series(start)
		if err != nil {
			t.Fatal(err)
		}
		all := take(series, 5)
		at := start.Add(-time.Second)
		for i, want := range all {
			if !want.After(at) || i == 0 && want.Before(start) {
				t.Fatalf("%v from %v: %v after %v", r, start, want, at)
			}
			if next := series.Next(at); !next.Equal(want) {
				t.Fatalf("%v from %v: Next(%v) = %v, want %v", r, start, at, next, want)
			}
			at = want
		}
		if next := series.Next(at); len(all) < 5 && !next.IsZero() {
			t.Fatalf("%v from %v: Next(%v) = %v, want none", r, start, at, next)
		}
	})
}

// FuzzParseSet checks that a set that can be written parses back to the same
// occurrences.
func FuzzParseSet(f *testing.F) {
	f.Add(setText)
	f.Add("DTSTART;VALUE=DATE:20260131\r\nRRULE:FREQ=WEEKLY;\r\n COUNT=3\r\nEXDATE;VALUE=DATE:20260207")
	f.Add("DTSTART:20260131T090000Z\nRDATE:20250131T090000Z,20260131T090000Z")
	f.Fuzz(func(t *testing.T, text string) {
		set, err := ParseSet(text, time.UTC)
		if err != nil {
			return
		}
		series, err := set.Series()
		if err != nil {
			return
		}
		encoded, err := set.MarshalText()
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		var again Set
		if err := again.UnmarshalText(encoded); err != nil {
			t.Fatalf("%q became %q: %v", text, encoded, err)
		}
		other, err := again.Series()
		if err != nil {
			t.Fatal(err)
		}
		if a, b := stamps(take(series, 5)), stamps(take(other, 5)); a != b {
			t.Fatalf("%q became %q\n%s\n%s", text, encoded, a, b)
		}
	})
}
