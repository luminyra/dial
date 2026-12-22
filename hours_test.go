package dial

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// randomSchedule returns a schedule with ends on multiples of ten minutes.
func randomSchedule(rng *rand.Rand, loc *time.Location, base Date) Schedule {
	spans := func(n int) []Span {
		var out []Span
		for range n {
			s := Span{Clock(10 * rng.IntN(144)), Clock(10 * rng.IntN(145))}
			if s.check() == nil {
				out = append(out, s)
			}
		}
		return out
	}
	s := Schedule{Location: loc}
	for d := range s.Week {
		s.Week[d] = spans(rng.IntN(4))
	}
	s.Week[time.Wednesday] = []Span{{9 * 60, 18 * 60}}
	if rng.IntN(5) == 0 {
		s.Week = MondayToFriday(Span{0, dayMinutes})
		s.Week[time.Saturday], s.Week[time.Sunday] = s.Week[1], s.Week[1]
	}
	if rng.IntN(3) > 0 {
		s.ExtraDay = []Span{{60, 150}, {8 * 60, 12 * 60}, {23 * 60, 90}}
		var days Days
		for i := range 8 {
			switch rng.IntN(5) {
			case 0:
				days.Holidays = append(days.Holidays, base.AddDays(i))
			case 1:
				days.Workdays = append(days.Workdays, base.AddDays(i))
			}
		}
		s.Calendar, _ = NewCalendar(days)
	}
	return s
}

// TestHoursAgainstMinutes compares the arithmetic with a table of every minute
// around each clock change.
func TestHoursAgainstMinutes(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	around(t, func(t *testing.T, loc *time.Location, from time.Time) {
		const minutes = 7 * dayMinutes
		at := func(i int) time.Time { return from.Add(time.Duration(i) * time.Minute) }
		for range 25 {
			base := DateOf(from.In(loc))
			s := randomSchedule(rng, loc, base)
			h, err := NewHours(s)
			if err != nil {
				t.Fatal(err)
			}
			spansOf := func(d Date) []Span {
				if s.Calendar != nil {
					if has(s.Calendar.holidays, d.days) {
						return nil
					}
					if has(s.Calendar.workdays, d.days) {
						return s.ExtraDay
					}
				}
				return s.Week[d.Weekday()]
			}
			open := func(at time.Time) bool {
				local := at.In(loc)
				c, d := Clock(local.Hour()*60+local.Minute()), DateOf(local)
				for _, s := range spansOf(d) {
					if c >= s.Start && (c < s.End || s.End <= s.Start) {
						return true
					}
				}
				for _, s := range spansOf(d.AddDays(-1)) {
					if s.End <= s.Start && c < s.End {
						return true
					}
				}
				return false
			}
			// worked[i] is the number of open minutes before minute i.
			worked := make([]int, minutes+1)
			for i := range minutes {
				worked[i+1] = worked[i]
				if open(at(i)) {
					worked[i+1]++
				}
				if h.Open(at(i)) != open(at(i)) {
					t.Fatalf("%+v: Open(%v) = %v", s, at(i).In(loc), h.Open(at(i)))
				}
			}
			for range 60 {
				a, b := rng.IntN(minutes), rng.IntN(minutes)
				want := time.Duration(worked[b]-worked[a]) * time.Minute
				if got := h.Between(at(a), at(b)); got != want {
					t.Fatalf("%+v: Between(%v, %v) = %v, want %v", s, at(a).In(loc), at(b).In(loc), got, want)
				}
				// The first minute by which enough is worked.
				n := rng.IntN(900)
				end := a
				for end < minutes && worked[end]-worked[a] < n {
					end++
				}
				if worked[end]-worked[a] == n {
					got, err := h.Add(at(a), time.Duration(n)*time.Minute)
					if err != nil || !got.Equal(at(end)) {
						t.Fatalf("%+v: Add(%v, %dm) = %v, want %v, %v", s, at(a).In(loc), n, got, at(end).In(loc), err)
					}
				}
				next := a
				for next < minutes && worked[next+1] == worked[a] {
					next++
				}
				if next < minutes {
					if got := h.NextOpen(at(a)); !got.Equal(at(next)) {
						t.Fatalf("%+v: NextOpen(%v) = %v, want %v", s, at(a).In(loc), got, at(next).In(loc))
					}
				}
			}
		}
	})
}

func TestHoursFractions(t *testing.T) {
	h, err := NewHours(Schedule{Week: MondayToFriday(MustSpan("09:00-18:00")), Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 24, 17, 59, 59, 999_999_000, time.UTC)
	next := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	if d := h.Between(at, next); d != time.Microsecond {
		t.Error(d)
	}
	if got, err := h.Add(at, 1500); err != nil || !got.Equal(next.Add(500)) {
		t.Errorf("%v, %v", got, err)
	}
	// Work that ends at closing time is due then.
	if got, err := h.Add(at, time.Microsecond); err != nil || got.Hour() != 18 {
		t.Errorf("%v, %v", got, err)
	}
	if got, err := h.Add(next.Add(-time.Hour), 0); err != nil || !got.Equal(next.Add(-time.Hour)) {
		t.Errorf("%v, %v", got, err)
	}
	if got := h.NextOpen(at); !got.Equal(at) {
		t.Error(got)
	}
}

func TestHoursLimits(t *testing.T) {
	nine := MustSpan("09:00-18:00")
	saturday, _ := NewCalendar(Days{Workdays: []Date{MustDate("2026-10-10")}})
	for name, s := range map[string]Schedule{
		"no location":       {Week: MondayToFriday(nine)},
		"no hours":          {Location: time.UTC},
		"bad span":          {Location: time.UTC, Week: MondayToFriday(Span{})},
		"bad extra span":    {Location: time.UTC, Week: MondayToFriday(nine), ExtraDay: []Span{{}}},
		"extra day unknown": {Location: time.UTC, Week: MondayToFriday(nine), Calendar: saturday},
	} {
		if _, err := NewHours(s); !errors.Is(err, ErrHours) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var week Week
	week[time.Sunday] = []Span{{0, 1}}
	h, err := NewHours(Schedule{Week: week, Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	if _, err := h.Add(now, math.MaxInt64); !errors.Is(err, ErrHours) {
		t.Error(err)
	}
	if _, err := h.Add(now, -1); !errors.Is(err, ErrHours) {
		t.Error(err)
	}
	if got := h.NextOpen(time.Date(9999, 12, 30, 0, 0, 0, 0, time.UTC)); !got.IsZero() {
		t.Error(got)
	}
	for _, far := range []int64{1 << 50, -1 << 50} {
		at := time.Unix(far, 0)
		h.Open(at)
		h.NextOpen(at)
		h.Between(at, at.Add(time.Hour))
	}
	always, err := NewHours(Schedule{Week: Week{{{0, dayMinutes}}, {{0, dayMinutes}}, {{0, dayMinutes}}, {{0, dayMinutes}}, {{0, dayMinutes}}, {{0, dayMinutes}}, {{0, dayMinutes}}}, Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	if d := always.Between(time.Time{}, now); d != math.MaxInt64 {
		t.Error(d)
	}
	if d := always.Between(now, time.Time{}); d != -math.MaxInt64 {
		t.Error(d)
	}
}
