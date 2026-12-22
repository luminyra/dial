package dial

import (
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// randomDays returns calendar data around a base date.
func randomDays(rng *rand.Rand, base Date) Days {
	var days Days
	switch rng.IntN(4) {
	case 0:
		days.Weekend = []time.Weekday{}
	case 1:
		for d := time.Sunday; d <= time.Saturday; d++ {
			if rng.IntN(2) == 0 && len(days.Weekend) < 6 {
				days.Weekend = append(days.Weekend, d)
			}
		}
	}
	for i := range 60 {
		switch d := base.AddDays(i - 30); rng.IntN(6) {
		case 0:
			days.Holidays = append(days.Holidays, d)
		case 1:
			days.Workdays = append(days.Workdays, d)
		}
	}
	rng.Shuffle(len(days.Holidays), func(i, j int) {
		days.Holidays[i], days.Holidays[j] = days.Holidays[j], days.Holidays[i]
	})
	days.Holidays = append(days.Holidays, days.Holidays...) // Repeated dates are fine.
	return days
}

// TestCalendarAgainstCounting compares the arithmetic with stepping through the
// days one by one.
func TestCalendarAgainstCounting(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	base := MustDate("2026-10-01")
	for range 400 {
		days := randomDays(rng, base)
		c, err := NewCalendar(days)
		if err != nil {
			t.Fatal(err)
		}
		worked := func(d Date) bool {
			if slices.Contains(days.Holidays, d) {
				return false
			}
			if slices.Contains(days.Workdays, d) {
				return true
			}
			if days.Weekend == nil {
				return d.Weekday() != time.Saturday && d.Weekday() != time.Sunday
			}
			for _, w := range days.Weekend {
				if w == d.Weekday() {
					return false
				}
			}
			return true
		}
		for range 30 {
			d := base.AddDays(rng.IntN(120) - 60)
			if c.IsBusinessDay(d) != worked(d) {
				t.Fatalf("%+v: IsBusinessDay(%v) = %v", days, d, !worked(d))
			}
			n, sign := rng.IntN(60), 1
			if rng.IntN(2) == 0 {
				sign = -1
			}
			want := d
			for left := n; left > 0; {
				if want = want.AddDays(sign); worked(want) {
					left--
				}
			}
			if got := c.Add(d, sign*n); got != want {
				t.Fatalf("%+v: Add(%v, %d) = %v, want %v", days, d, sign*n, got, want)
			}
			to, count := d.AddDays(rng.IntN(100)), 0
			for x := d; x != to; x = x.AddDays(1) {
				if worked(x) {
					count++
				}
			}
			if got := c.Count(d, to); got != count || c.Count(to, d) != -count {
				t.Fatalf("%+v: Count(%v, %v) = %d, want %d", days, d, to, got, count)
			}
			next, prev := d, d
			for !worked(next) {
				next = next.AddDays(1)
			}
			for !worked(prev) {
				prev = prev.AddDays(-1)
			}
			if c.OnOrAfter(d) != next || c.OnOrBefore(d) != prev || c.Next(d) != c.Add(d, 1) || c.Prev(d) != c.Add(d, -1) {
				t.Fatalf("%+v: wrong neighbours of %v", days, d)
			}
		}
	}
}

func TestCalendarLimits(t *testing.T) {
	d := MustDate("2026-12-24")
	for name, days := range map[string]Days{
		"conflict":     {Holidays: []Date{d}, Workdays: []Date{d}},
		"no work":      {Weekend: []time.Weekday{0, 1, 2, 3, 4, 5, 6}},
		"weekday 7":    {Weekend: []time.Weekday{7}},
		"weekday -1":   {Weekend: []time.Weekday{-1}},
		"weekday huge": {Weekend: []time.Weekday{math.MaxInt}},
	} {
		if _, err := NewCalendar(days); !errors.Is(err, ErrCalendar) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var c Calendar
	if c.Add(d, 2) != MustDate("2026-12-28") || c.IsBusinessDay(MustDate("2026-12-26")) {
		t.Error("the zero Calendar is not Monday to Friday")
	}
	for _, n := range []int{math.MaxInt, math.MinInt} {
		if _, err := c.Add(d, n).MarshalText(); !errors.Is(err, ErrDate) {
			t.Errorf("Add(%d) = %v", n, c.Add(d, n))
		}
	}
}

func TestDaysDecode(t *testing.T) {
	var days Days
	if err := json.Unmarshal([]byte(`{"weekend":[5,6],"holidays":["2026-10-01"],"workdays":["2026-10-10"]}`), &days); err != nil {
		t.Fatal(err)
	}
	c, err := NewCalendar(days)
	if err != nil {
		t.Fatal(err)
	}
	for s, want := range map[string]bool{
		"2026-10-01": false, "2026-10-09": false, "2026-10-10": true, "2026-10-17": false, "2026-10-18": true,
	} {
		if c.IsBusinessDay(MustDate(s)) != want {
			t.Errorf("%s: %v", s, !want)
		}
	}
	if err := json.Unmarshal([]byte(`{"holidays":["2026-02-30"]}`), &days); !errors.Is(err, ErrDate) {
		t.Error(err)
	}
}
