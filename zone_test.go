package dial

import (
	"math/rand/v2"
	"testing"
	"time"
)

// Zones with clock changes of every kind: at 02:00 and at midnight, forward and
// backward, by half an hour, by a whole day, and west and east of Greenwich.
var clockChanges = []struct{ zone, date string }{
	{"America/New_York", "2026-03-08"},
	{"America/New_York", "2026-11-01"},
	{"Europe/Berlin", "2026-03-29"},
	{"Europe/Berlin", "2026-10-25"},
	{"Europe/London", "2026-10-25"},
	{"America/Sao_Paulo", "2018-11-04"}, // Midnight is skipped.
	{"America/Sao_Paulo", "2018-02-17"}, // 23:00 to midnight repeats.
	{"America/Havana", "2026-11-01"},    // 00:00 to 01:00 repeats.
	{"Australia/Lord_Howe", "2026-04-05"},
	{"Australia/Lord_Howe", "2026-10-04"},
	{"Pacific/Apia", "2011-12-30"},      // The day is skipped.
	{"Pacific/Kwajalein", "1969-09-30"}, // Most of the day repeats.
	{"Asia/Pyongyang", "2018-05-04"},
	{"Asia/Shanghai", "1940-06-01"},
	{"Asia/Shanghai", "2026-12-24"}, // No change.
	{"UTC", "2026-12-24"},
}

// around calls f for each clock change with a location and an instant about
// two days before it.
func around(t *testing.T, f func(t *testing.T, loc *time.Location, from time.Time)) {
	for _, c := range clockChanges {
		t.Run(c.zone+"/"+c.date, func(t *testing.T) {
			loc := zoneOf(t, c.zone)
			f(t, loc, MustDate(c.date).AddDays(-2).In(loc).Truncate(time.Hour))
		})
	}
}

// TestResolve compares resolve with its definition: the first instant whose
// wall time is not earlier.
func TestResolve(t *testing.T) {
	around(t, func(t *testing.T, loc *time.Location, from time.Time) {
		const step = 5 * time.Minute
		type entry struct {
			at   time.Time
			wall int64
		}
		var all []entry
		wallMinutes := func(at time.Time) int64 {
			day, tod := wallOf(at.In(loc))
			return int64(day)*dayMinutes + int64(tod/time.Minute)
		}
		for at := from; at.Before(from.Add(6 * 24 * time.Hour)); at = at.Add(step) {
			all = append(all, entry{at, wallMinutes(at)})
		}
		for wall := all[0].wall; wall < all[0].wall+4*dayMinutes; wall += 5 {
			var want time.Time
			for _, e := range all {
				if e.wall >= wall {
					want = e.at
					break
				}
			}
			got := resolve(int(wall/dayMinutes), time.Duration(wall%dayMinutes)*time.Minute, loc)
			if !got.Equal(want) {
				t.Fatalf("day %v minute %d: got %v, want %v", Date{int(wall / dayMinutes)}, wall%dayMinutes, got, want.In(loc))
			}
		}
	})
}

// TestCivil compares the calendar arithmetic with package time.
func TestCivil(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	epoch := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	check := func(day int) {
		want := epoch.AddDate(0, 0, day)
		y, m, d := civil(day)
		if wy, wm, wd := want.Date(); y != wy || m != wm || d != wd || weekday(day) != want.Weekday() {
			t.Fatalf("civil(%d) = %d-%d-%d %v, want %v", day, y, m, d, weekday(day), want)
		}
		if n := dayNumber(y, m, d); n != day {
			t.Fatalf("dayNumber(%d-%d-%d) = %d, want %d", y, m, d, n, day)
		}
		if last := want.AddDate(0, 0, monthDays(y, m)-d+1); last.Day() != 1 || last.Month() == m {
			t.Fatalf("monthDays(%d, %v) = %d", y, m, monthDays(y, m))
		}
		if n := (Date{day}).YearDay(); n != want.YearDay() {
			t.Fatalf("YearDay of %v = %d", want, n)
		}
	}
	for day := range 2 * eraDays {
		check(day)
	}
	for range 100_000 {
		check(rng.IntN(20_000_000) - 10_000_000)
	}
	if (Date{unixDay}).String() != "1970-01-01" || (Date{maxDay}).String() != "9999-12-31" {
		t.Error("wrong constants")
	}
}
