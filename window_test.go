package dial

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestClockAndSpanText(t *testing.T) {
	for _, s := range []string{"00:00", "09:30", "23:59", "24:00"} {
		if c, err := ParseClock(s); err != nil || c.String() != s {
			t.Errorf("ParseClock(%q) = %v, %v", s, c, err)
		}
	}
	for _, s := range []string{"", "9:30", "24:01", "25:00", "12:60", "+1:00", "-1:00", "12-00", "12:3a", "12:000"} {
		if _, err := ParseClock(s); !errors.Is(err, ErrHours) {
			t.Errorf("ParseClock(%q): %v", s, err)
		}
	}
	for _, s := range []string{"22:00-07:00", "00:00-24:00", "09:00-17:30", "22:00-00:00"} {
		if span, err := ParseSpan(s); err != nil || span.String() != s {
			t.Errorf("ParseSpan(%q) = %v, %v", s, span, err)
		}
	}
	for _, s := range []string{"", "09:00", "09:00-09:00", "24:00-07:00", "00:00-00:00", "09:00-17:30-18:00", "9-17"} {
		if _, err := ParseSpan(s); !errors.Is(err, ErrHours) {
			t.Errorf("ParseSpan(%q): %v", s, err)
		}
	}
	mustPanic(t, func() { MustSpan("noon") })

	type config struct {
		Quiet Span  `json:"quiet"`
		At    Clock `json:"at"`
	}
	in := config{MustSpan("22:00-07:00"), 9 * 60}
	text, err := json.Marshal(in)
	if want := `{"quiet":"22:00-07:00","at":"09:00"}`; err != nil || string(text) != want {
		t.Fatalf("%s, %v", text, err)
	}
	var out config
	if err := json.Unmarshal(text, &out); err != nil || out != in {
		t.Fatalf("%+v, %v", out, err)
	}
	for _, bad := range []string{`{"quiet":"x"}`, `{"at":"x"}`} {
		if err := json.Unmarshal([]byte(bad), &out); !errors.Is(err, ErrHours) || out != in {
			t.Errorf("%s: %+v, %v", bad, out, err)
		}
	}
	if _, err := json.Marshal(config{}); !errors.Is(err, ErrHours) {
		t.Errorf("the zero Span encodes: %v", err)
	}
	if _, err := Clock(-1).MarshalText(); !errors.Is(err, ErrHours) {
		t.Error(err)
	}
	if s := Clock(2000).String(); s != "Clock(2000)" {
		t.Error(s)
	}
}

func TestNewWindowRejects(t *testing.T) {
	for _, c := range []struct {
		span Span
		loc  *time.Location
	}{
		{Span{}, time.UTC}, {Span{60, 60}, time.UTC}, {Span{-1, 60}, time.UTC}, {Span{0, dayMinutes + 1}, time.UTC},
		{Span{dayMinutes, 60}, time.UTC}, {Span{0, dayMinutes}, time.UTC}, {Span{60, 120}, nil},
	} {
		if _, err := NewWindow(c.span, c.loc); !errors.Is(err, ErrHours) {
			t.Errorf("NewWindow(%v, %v): %v", c.span, c.loc, err)
		}
	}
	var zero Window
	now := time.Now()
	if zero.Open(now) || !zero.OpenUntil(now).IsZero() || !zero.NextOpen(now).IsZero() {
		t.Error("the zero Window opens")
	}
}

// quietUntil is the usual way to compute the end of quiet hours: compare the
// local time with both ends and build the end with time.Date. It returns the
// zero time outside them.
func quietUntil(span Span, loc *time.Location, now time.Time) time.Time {
	local := now.In(loc)
	y, m, d := local.Date()
	minute := Clock(local.Hour()*60 + local.Minute())
	at := func(day int) time.Time { return time.Date(y, m, d+day, int(span.End)/60, int(span.End)%60, 0, 0, loc) }
	if span.Start < span.End {
		if minute >= span.Start && minute < span.End {
			return at(0)
		}
		return time.Time{}
	}
	switch {
	case minute >= span.Start:
		return at(1)
	case minute < span.End:
		return at(0)
	}
	return time.Time{}
}

var testSpans = []string{
	"22:00-07:00", "12:00-14:00", "00:00-06:00", "18:00-24:00", "23:59-00:00", "00:00-00:01", "00:01-00:00",
	"01:10-01:40", "02:10-02:40", "02:00-03:00", "22:00-01:30", "22:00-02:00", "22:00-02:30", "01:30-02:30",
	"02:30-05:00", "23:30-00:30", "00:30-23:30", "12:00-11:00",
}

// TestWindowAgainstQuietUntil compares a window minute by minute with the usual
// computation. Whether the window is open always agrees. The end agrees with
// the first minute at which the usual computation reports open no more, and
// with the end it computes unless a clock change comes before it.
func TestWindowAgainstQuietUntil(t *testing.T) {
	around(t, func(t *testing.T, loc *time.Location, from time.Time) {
		const minutes = 6 * dayMinutes
		for _, text := range testSpans {
			span := MustSpan(text)
			w, err := NewWindow(span, loc)
			if err != nil {
				t.Fatal(err)
			}
			at := func(i int) time.Time { return from.Add(time.Duration(i) * time.Minute) }
			var nextClosed, nextOpen time.Time
			for i := minutes; i >= 0; i-- {
				now := at(i)
				quiet := quietUntil(span, loc, now)
				open := !quiet.IsZero()
				if w.Open(now) != open || w.Open(now.Add(time.Minute-1)) != open {
					t.Fatalf("%s at %v: open %v, want %v", text, now.In(loc), w.Open(now), open)
				}
				if open {
					nextOpen = now
				} else {
					nextClosed = now
				}
				if i > minutes-2*dayMinutes {
					continue // The next change may not be known yet.
				}
				got := w.OpenUntil(now.Add(time.Second))
				if open && !got.Equal(nextClosed) || !open && !got.IsZero() {
					t.Fatalf("%s at %v: open until %v, want %v", text, now.In(loc), got, nextClosed.In(loc))
				}
				if next := w.NextOpen(now); !next.Equal(nextOpen) {
					t.Fatalf("%s at %v: next open %v, want %v", text, now.In(loc), next, nextOpen.In(loc))
				}
				if open && !quiet.Equal(got) {
					start, end := now.In(loc).ZoneBounds()
					near := !start.IsZero() && now.Sub(start) < 25*time.Hour || !end.IsZero() && !(end.After(got) && end.After(quiet))
					if !near {
						t.Fatalf("%s at %v: open until %v, but %v by the usual computation", text, now.In(loc), got, quiet)
					}
				}
			}
		}
	})
}

// TestWindowAgainstQuietUntilAllYear makes the same comparison every 7 minutes
// for a year in many zones, and requires the same end whenever the zone's
// clocks do not change on the day or the next.
func TestWindowAgainstQuietUntilAllYear(t *testing.T) {
	for _, zone := range []string{"UTC", "Asia/Shanghai", "Asia/Kolkata", "America/New_York", "Europe/Berlin", "Australia/Lord_Howe", "America/St_Johns", "Pacific/Chatham"} {
		loc := zoneOf(t, zone)
		for _, text := range testSpans {
			span := MustSpan(text)
			w, _ := NewWindow(span, loc)
			differ := 0
			for at := time.Date(2026, 1, 1, 0, 0, 0, 0, loc); at.Year() == 2026; at = at.Add(7 * time.Minute) {
				got, usual := w.OpenUntil(at), quietUntil(span, loc, at)
				if got.IsZero() != usual.IsZero() {
					t.Fatalf("%s %s at %v: %v, want %v", zone, text, at, got, usual)
				}
				if got.Equal(usual) {
					continue
				}
				differ++
				y, m, d := at.Date()
				_, a := time.Date(y, m, d, 0, 0, 0, 0, loc).Zone()
				_, b := time.Date(y, m, d+2, 0, 0, 0, 0, loc).Zone()
				if a == b {
					t.Fatalf("%s %s at %v: %v, want %v", zone, text, at, got, usual)
				}
			}
			if differ > 0 {
				t.Logf("%s %s: %d instants differ, all next to a clock change", zone, text, differ)
			}
		}
	}
}

func TestWindowClockChanges(t *testing.T) {
	newYork := zoneOf(t, "America/New_York")
	for _, c := range []struct{ name, span, at, want string }{
		{"the end is skipped", "22:00-02:30", "2026-03-08T01:50:00-05:00", "2026-03-08T03:00:00-04:00"},
		{"the hour is repeated", "22:00-07:00", "2026-10-31T23:00:00-04:00", "2026-11-01T07:00:00-05:00"},
		{"the end is repeated", "22:00-01:30", "2026-10-31T23:00:00-04:00", "2026-11-01T01:30:00-04:00"},
		{"the second pass", "22:00-01:30", "2026-11-01T01:10:00-05:00", "2026-11-01T01:30:00-05:00"},
	} {
		w, _ := NewWindow(MustSpan(c.span), newYork)
		at, _ := time.Parse(time.RFC3339, c.at)
		if got := w.OpenUntil(at).Format(time.RFC3339); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	a, _ := NewWindow(MustSpan("22:00-07:00"), newYork)
	b, _ := NewWindow(MustSpan("22:00-07:00"), newYork)
	if a != b {
		t.Error("equal windows differ")
	}
}
