package dial

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

func TestCycleKeepsTheAnchorDay(t *testing.T) {
	loc := zoneOf(t, "Asia/Shanghai")
	for _, c := range []struct {
		anchor string
		every  int
		unit   Freq
		want   []string
	}{
		{"2027-10-31", 1, Monthly, []string{"2027-10-31", "2027-11-30", "2027-12-31", "2028-01-31", "2028-02-29", "2028-03-31", "2028-04-30"}},
		{"2026-01-30", 1, Monthly, []string{"2026-01-30", "2026-02-28", "2026-03-30"}},
		{"2025-11-30", 3, Monthly, []string{"2025-11-30", "2026-02-28", "2026-05-30", "2026-08-30"}},
		{"2024-02-29", 1, Yearly, []string{"2024-02-29", "2025-02-28", "2026-02-28", "2027-02-28", "2028-02-29"}},
		{"2026-12-24", 2, Weekly, []string{"2026-12-24", "2027-01-07", "2027-01-21"}},
		{"2026-12-24", 30, Daily, []string{"2026-12-24", "2027-01-23", "2027-02-22"}},
	} {
		cycle, err := NewCycle(MustDate(c.anchor).In(loc), c.every, c.unit)
		if err != nil {
			t.Fatal(err)
		}
		i := 0
		for p := range cycle.Periods(0) {
			if i == len(c.want)-1 {
				break
			}
			if p.Index != i || DateOf(p.Start).String() != c.want[i] || DateOf(p.End).String() != c.want[i+1] {
				t.Errorf("%s every %d %v: period %d is %v to %v, want %v", c.anchor, c.every, c.unit, i, p.Start, p.End, c.want[i:i+2])
			}
			i++
		}
	}
	cycle, _ := NewCycle(MustDate("2026-03-31").In(loc), 1, Monthly)
	if p := cycle.Period(-1); DateOf(p.Start).String() != "2026-02-28" || p.Index != -1 || !p.End.Equal(MustDate("2026-03-31").In(loc)) {
		t.Errorf("%+v", p)
	}
}

// TestCyclePartitionsTime checks that PeriodAt finds the one period that
// contains an instant, near clock changes and at random.
func TestCyclePartitionsTime(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	around(t, func(t *testing.T, loc *time.Location, from time.Time) {
		for range 60 {
			anchor := from.Add(time.Duration(rng.Int64N(int64(6 * 24 * time.Hour))))
			if rng.IntN(2) == 0 {
				anchor = DateOf(anchor.In(loc)).In(loc)
			}
			unit := Daily + Freq(rng.IntN(4))
			c, err := NewCycle(anchor.In(loc), 1+rng.IntN(3), unit)
			if err != nil {
				t.Fatal(err)
			}
			for n := -40; n < 40; n++ {
				p, next := c.Period(n), c.Period(n+1)
				if !p.End.Equal(next.Start) || p.End.Before(p.Start) {
					t.Fatalf("%v: %+v then %+v", c, p, next)
				}
				if p.Start.Equal(p.End) {
					if loc.String() != "Pacific/Apia" {
						t.Fatalf("empty period %+v", p)
					}
					continue
				}
				for _, at := range []time.Time{p.Start, p.End.Add(-1), p.Start.Add(p.End.Sub(p.Start) / 2)} {
					if got := c.PeriodAt(at.UTC()); got != p || !got.Contains(at) {
						t.Fatalf("PeriodAt(%v) = %+v, want %+v", at, got, p)
					}
				}
				if p.Contains(p.End) || p.Contains(p.Start.Add(-1)) {
					t.Fatal("not half-open")
				}
			}
			at := from.Add(time.Duration(rng.Int64N(math.MaxInt64)))
			if p := c.PeriodAt(at); !p.Contains(at) {
				t.Fatalf("PeriodAt(%v) = %+v", at, p)
			}
		}
	})
}

func TestCycleClockChanges(t *testing.T) {
	newYork := zoneOf(t, "America/New_York")
	c, _ := NewCycle(time.Date(2026, 2, 8, 2, 30, 0, 0, newYork), 1, Monthly)
	if got := c.Period(1).Start.Format(time.RFC3339); got != "2026-03-08T03:00:00-04:00" {
		t.Error(got)
	}
	if got := c.Period(2).Start.Format(time.RFC3339); got != "2026-04-08T02:30:00-04:00" {
		t.Error(got)
	}
	// An anchor in the second pass of the repeated hour is kept to the instant.
	second := time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC).In(newYork)
	c, _ = NewCycle(second, 1, Daily)
	if p := c.Period(0); !p.Start.Equal(second) || c.PeriodAt(second) != p || c.PeriodAt(second.Add(-1)).Index != -1 {
		t.Errorf("%+v", p)
	}
}

func TestCycleLimits(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		anchor time.Time
		every  int
		unit   Freq
	}{
		{now, 0, Monthly}, {now, -1, Monthly}, {now, 1, Hourly}, {now, 1, 0}, {now, 1, 99}, {now, math.MaxInt, Yearly},
		{time.Time{}, 1, Monthly}, {time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), 1, Monthly},
	} {
		if _, err := NewCycle(c.anchor, c.every, c.unit); !errors.Is(err, ErrCycle) {
			t.Errorf("NewCycle(%v, %d, %v): %v", c.anchor, c.every, c.unit, err)
		}
	}
	for _, unit := range []Freq{Daily, Weekly, Monthly, Yearly} {
		c, err := NewCycle(now, 1, unit)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{math.MaxInt, math.MaxInt - 1, math.MinInt, 4_000_000, -4_000_000, 10_000_000} {
			if p := c.Period(n); !p.IsZero() {
				t.Errorf("%v period %d = %+v", unit, n, p)
			}
		}
		for _, at := range []time.Time{time.Unix(1<<50, 0), time.Unix(-1<<50, 0), {}} {
			if p := c.PeriodAt(at); !p.IsZero() && !p.Contains(at) {
				t.Errorf("%v at %v = %+v", unit, at, p)
			}
		}
		end := time.Date(9999, 12, 31, 23, 0, 0, 0, time.UTC)
		if p := c.PeriodAt(end); !p.IsZero() {
			t.Errorf("%v at %v = %+v", unit, end, p)
		}
	}
	yearly, _ := NewCycle(now, 1000, Yearly)
	n := 0
	for range yearly.Periods(0) {
		n++
	}
	if n != 7 { // The last one starts in 8026 and ends in 9026.
		t.Errorf("%d periods", n)
	}
	var zero Cycle
	if !zero.Period(0).IsZero() || !zero.Period(1).IsZero() || !zero.PeriodAt(now).IsZero() {
		t.Error("the zero Cycle has periods")
	}
	a, _ := NewCycle(time.Now(), 1, Monthly)
	b, _ := NewCycle(a.Period(0).Start, 1, Monthly)
	if a != b {
		t.Error("equal cycles differ")
	}
	if Freq(99).String() != "Freq(99)" || Monthly.String() != "MONTHLY" {
		t.Error("wrong names")
	}
}
