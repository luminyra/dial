package dial

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

func stamps(times []time.Time) string {
	out := make([]string, len(times))
	for i, t := range times {
		out[i] = t.Format("2006-01-02T15:04:05Z07:00")
	}
	return fmt.Sprint(out)
}

func TestSeriesClockChanges(t *testing.T) {
	newYork := zoneOf(t, "America/New_York")
	for _, c := range []struct{ name, start, rule, want string }{
		{
			"a skipped time happens at the change", "2026-03-07T02:30:00-05:00", "FREQ=DAILY;COUNT=3",
			"[2026-03-07T02:30:00-05:00 2026-03-08T03:00:00-04:00 2026-03-09T02:30:00-04:00]",
		},
		{
			"several skipped times are one", "2026-03-08T01:30:00-05:00", "FREQ=MINUTELY;INTERVAL=15;COUNT=5",
			"[2026-03-08T01:30:00-05:00 2026-03-08T01:45:00-05:00 2026-03-08T03:00:00-04:00 2026-03-08T03:15:00-04:00 2026-03-08T03:30:00-04:00]",
		},
		{
			"a repeated time happens once", "2026-10-31T01:30:00-04:00", "FREQ=DAILY;COUNT=3",
			"[2026-10-31T01:30:00-04:00 2026-11-01T01:30:00-04:00 2026-11-02T01:30:00-05:00]",
		},
		{
			"hourly pauses in the second pass", "2026-11-01T00:00:00-04:00", "FREQ=HOURLY;COUNT=4",
			"[2026-11-01T00:00:00-04:00 2026-11-01T01:00:00-04:00 2026-11-01T02:00:00-05:00 2026-11-01T03:00:00-05:00]",
		},
		{
			"a start in the second pass", "2026-11-01T01:30:00-05:00", "FREQ=MINUTELY;INTERVAL=10;COUNT=3",
			"[2026-11-01T01:30:00-05:00 2026-11-01T02:00:00-05:00 2026-11-01T02:10:00-05:00]",
		},
		{
			"the last day by date", "2026-12-24T09:00:00-05:00", "FREQ=DAILY;UNTIL=20261226",
			"[2026-12-24T09:00:00-05:00 2026-12-25T09:00:00-05:00 2026-12-26T09:00:00-05:00]",
		},
		{
			"the last day by local time", "2026-12-24T09:00:00-05:00", "FREQ=DAILY;UNTIL=20261226T085959",
			"[2026-12-24T09:00:00-05:00 2026-12-25T09:00:00-05:00]",
		},
	} {
		start, err := time.Parse(time.RFC3339, c.start)
		if err != nil {
			t.Fatal(err)
		}
		if got := stamps(take(mustSeries(t, start.In(newYork), c.rule), 10)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	utcRule := mustSeries(t, time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC), "FREQ=HOURLY;COUNT=4")
	if got := take(utcRule, 9); len(got) != 4 || got[3].Sub(got[0]) != 3*time.Hour {
		t.Error("in UTC an hourly rule does not count elapsed time")
	}
}

// TestSeriesAgainstMinutes compares rules around clock changes with a check of
// every local minute, and Next, After and Between with the whole list.
func TestSeriesAgainstMinutes(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 10))
	around(t, func(t *testing.T, loc *time.Location, from time.Time) {
		for range 60 {
			start := from.Add(time.Duration(rng.IntN(2*dayMinutes)) * time.Minute).In(loc)
			r := Rule{Freq: Minutely + Freq(rng.IntN(3)), Interval: 1 + rng.IntN(4)}
			if r.Freq == Minutely {
				r.Interval = []int{1, 7, 15, 30, 50, 90}[rng.IntN(6)]
			}
			if rng.IntN(3) == 0 {
				r.ByHour = []int{rng.IntN(4), rng.IntN(24), 23}
			}
			if rng.IntN(3) == 0 {
				r.ByMinute = []int{rng.IntN(60), 30, 0}
			}
			if rng.IntN(3) == 0 {
				r.ByDay = OnDays(time.Weekday(rng.IntN(7)), time.Weekday(rng.IntN(7)))
			}
			day0, tod := wallOf(start)
			wall0 := day0*dayMinutes + int(tod/time.Minute)
			var want []time.Time
			for wall := wall0; wall < (day0+6)*dayMinutes; wall++ {
				hour, minute := wall/60, wall%60
				var ok bool
				switch r.Freq {
				case Minutely:
					ok = (wall-wall0)%r.Interval == 0 && (r.ByMinute == nil || slices.Contains(r.ByMinute, minute))
				case Hourly:
					ok = (hour-wall0/60)%r.Interval == 0 && (minute == wall0%60 && r.ByMinute == nil || slices.Contains(r.ByMinute, minute))
				default:
					ok = (wall/dayMinutes-day0)%r.Interval == 0 && (minute == wall0%60 && r.ByMinute == nil || slices.Contains(r.ByMinute, minute)) &&
						(r.ByHour != nil || hour%24 == wall0/60%24)
				}
				ok = ok && (r.ByHour == nil || slices.Contains(r.ByHour, hour%24)) &&
					(r.ByDay == nil || slices.ContainsFunc(r.ByDay, func(d WeekdayNum) bool { return d.Day == weekday(wall/dayMinutes) }))
				if !ok {
					continue
				}
				at := resolve(wall/dayMinutes, time.Duration(wall%dayMinutes)*time.Minute, loc)
				if wall == wall0 {
					at = start
				}
				if !at.Before(start) && (len(want) == 0 || at.After(want[len(want)-1])) && (wall == wall0 || at.After(start)) {
					want = append(want, at)
				}
			}
			s, err := r.Series(start)
			if err != nil {
				t.Fatal(err)
			}
			got := take(s, len(want))
			if !slices.EqualFunc(got, want, time.Time.Equal) {
				t.Fatalf("%v from %v\n got %v\nwant %v", r, start, stamps(got), stamps(want))
			}
			for range 40 {
				a := start.Add(time.Duration(rng.IntN(5*dayMinutes)-60) * time.Minute)
				b := a.Add(time.Duration(rng.IntN(dayMinutes)) * time.Minute)
				i, _ := slices.BinarySearchFunc(want, a, time.Time.Compare)
				j, _ := slices.BinarySearchFunc(want, b, time.Time.Compare)
				if j < len(want) {
					if between := slices.Collect(s.Between(a, b)); !slices.EqualFunc(between, want[i:j], time.Time.Equal) {
						t.Fatalf("%v from %v: Between(%v, %v)\n got %v\nwant %v", r, start, a, b, stamps(between), stamps(want[i:j]))
					}
					if want[j].Equal(b) {
						j++
					}
				}
				if j < len(want) {
					if next := s.Next(b); !next.Equal(want[j]) {
						t.Fatalf("%v from %v: Next(%v) = %v, want %v", r, start, b, next, want[j])
					}
				}
			}
		}
	})
}

// TestWeekNumbers compares BYWEEKNO with time.Time.ISOWeek for 400 years, after
// which the calendar repeats.
func TestWeekNumbers(t *testing.T) {
	weeks := make(map[int][]int)
	first, last := dayNumber(2000, 1, 1), dayNumber(2400, 1, 1)
	inYear := make(map[int]int) // The last week of each week-year.
	iso := func(day int) (int, int) { return time.Unix(int64(day-unixDay)*daySeconds, 0).UTC().ISOWeek() }
	for day := first - 7; day < last+7; day++ {
		y, w := iso(day)
		inYear[y] = max(inYear[y], w)
	}
	start := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, n := range []int{1, 2, 26, 52, 53, -1, -2, -52, -53} {
		r := Rule{Freq: Yearly, ByWeekNo: []int{n}, Until: UntilDate(Date{last - 1})}
		s, err := r.Series(start)
		if err != nil {
			t.Fatal(err)
		}
		for at := range s.All() {
			weeks[n] = append(weeks[n], DateOf(at).days)
		}
		var want []int
		for day := first; day < last; day++ {
			if y, w := iso(day); w == n || w-inYear[y]-1 == n {
				want = append(want, day)
			}
		}
		if !slices.Equal(weeks[n], want) {
			t.Errorf("week %d: %d days, want %d", n, len(weeks[n]), len(want))
		}
	}
	// python-dateutil 4.0.0 takes January 2, 2022 for a day of week 53 of 2021,
	// a year with 52 weeks, so this rule is not among the recorded vectors.
	s := mustSeries(t, time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC), "FREQ=YEARLY;BYWEEKNO=52;BYDAY=FR,MO,SU,TU;BYSETPOS=1,4")
	if got := stamps(take(s, 2)); got != "[2022-01-02T00:00:00Z 2022-12-30T00:00:00Z]" {
		t.Error(got)
	}
}

func TestSeriesParts(t *testing.T) {
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC) // A Thursday.
	for _, c := range []struct{ rule, want string }{
		// Plain and numbered days in one list add up.
		{"FREQ=MONTHLY;BYDAY=SU,1MO;COUNT=4", "[2026-12-27T09:00:00Z 2027-01-03T09:00:00Z 2027-01-04T09:00:00Z 2027-01-10T09:00:00Z]"},
		// Positions count from the beginning of the week, not from the start.
		{"FREQ=WEEKLY;BYDAY=TU,TH,FR;BYSETPOS=2,3;COUNT=3", "[2026-12-24T09:00:00Z 2026-12-25T09:00:00Z 2026-12-31T09:00:00Z]"},
		// Second 60 is the last one of a minute.
		{"FREQ=DAILY;BYSECOND=59,60;COUNT=2", "[2026-12-24T09:00:59Z 2026-12-25T09:00:59Z]"},
		{"FREQ=MONTHLY;BYMONTHDAY=31;COUNT=3", "[2026-12-31T09:00:00Z 2027-01-31T09:00:00Z 2027-03-31T09:00:00Z]"},
		{"FREQ=HOURLY;BYMINUTE=0,20,40;BYSETPOS=-1;COUNT=2", "[2026-12-24T09:40:00Z 2026-12-24T10:40:00Z]"},
		{"FREQ=DAILY;UNTIL=20261224T085959Z", "[]"},
		{"FREQ=SECONDLY;UNTIL=20200101", "[]"},
	} {
		if got := stamps(take(mustSeries(t, start, c.rule), 10)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.rule, got, c.want)
		}
	}
}

// TestSeriesEnds runs rules that never match, or match absurdly rarely. Each
// has to end by itself.
func TestSeriesEnds(t *testing.T) {
	start := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	far := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for _, rule := range []string{
		"FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=MONTHLY;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=HOURLY;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=MINUTELY;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=SECONDLY;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=SECONDLY;BYMONTH=4;BYMONTHDAY=31;BYDAY=MO",
		"FREQ=MONTHLY;BYDAY=6MO",
		"FREQ=YEARLY;BYDAY=53MO;BYMONTH=1",
		"FREQ=WEEKLY;BYSETPOS=300;BYDAY=MO",
		"FREQ=SECONDLY;BYSETPOS=2;BYHOUR=1",
		"FREQ=MINUTELY;INTERVAL=2;BYMINUTE=1",
		"FREQ=SECONDLY;INTERVAL=2;BYSECOND=1,3,5",
		"FREQ=SECONDLY;INTERVAL=86400;BYHOUR=1",
		"FREQ=SECONDLY;INTERVAL=7;BYSECOND=1;BYMINUTE=1;BYHOUR=1;BYYEARDAY=366;BYMONTH=1",
		"FREQ=HOURLY;INTERVAL=168;BYDAY=MO",
		"FREQ=YEARLY;INTERVAL=4;BYMONTH=2;BYMONTHDAY=29", // From 1970: never.
		"FREQ=DAILY;INTERVAL=7;BYDAY=MO",
		"FREQ=SECONDLY;INTERVAL=100000000;BYMONTH=2;BYMONTHDAY=30",
	} {
		begin := time.Now()
		s := mustSeries(t, start, rule)
		if got := take(s, 1); len(got) != 0 {
			t.Errorf("%s: %v", rule, got)
		}
		if got := s.Next(far); !got.IsZero() {
			t.Errorf("%s: %v", rule, got)
		}
		if d := time.Since(begin); d > 30*time.Second {
			t.Errorf("%s took %v", rule, d)
		}
	}
	if got := take(mustSeries(t, start, "FREQ=YEARLY;INTERVAL=100000000"), 2); len(got) != 1 {
		t.Error(got)
	}
	// Endless rules run to the end of year 9999.
	s := mustSeries(t, start, "FREQ=YEARLY")
	n := 0
	var last time.Time
	for at := range s.All() {
		n, last = n+1, at
	}
	if n != 9999-1970+1 || last.Year() != 9999 {
		t.Errorf("%d occurrences to %v", n, last)
	}
	for _, rule := range []string{"FREQ=SECONDLY", "FREQ=DAILY", "FREQ=MONTHLY", "FREQ=WEEKLY"} {
		s := mustSeries(t, start, rule)
		if got := s.Next(time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)); !got.IsZero() {
			t.Errorf("%s: %v", rule, got)
		}
		for _, at := range []time.Time{time.Unix(1<<50, 0), {}, time.Unix(-1<<50, 0)} {
			if got := s.Next(at); at.Year() < 1970 != got.Equal(start) {
				t.Errorf("%s: Next(%v) = %v", rule, at, got)
			}
		}
	}
	// A rare one is found: February 29 on a Monday, every seventh year.
	s = mustSeries(t, start, "FREQ=YEARLY;INTERVAL=7;BYMONTH=2;BYMONTHDAY=29;BYDAY=MO")
	if got := s.Next(far); got.IsZero() || got.Weekday() != time.Monday || got.Day() != 29 || (got.Year()-1970)%7 != 0 {
		t.Error(got)
	}
}

func TestSetDates(t *testing.T) {
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
	rule, err := ParseRule("FREQ=DAILY;COUNT=5")
	if err != nil {
		t.Fatal(err)
	}
	set := Set{
		Start: at(24, 9), Rule: rule,
		RDates:  []time.Time{at(30, 9), at(25, 12), at(20, 9), at(26, 9), at(27, 12), at(25, 12)},
		ExDates: []time.Time{at(25, 9), at(27, 12), at(1, 1)},
	}
	s, err := set.Series()
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{at(20, 9), at(24, 9), at(25, 12), at(26, 9), at(27, 9), at(28, 9), at(30, 9)}
	if got := slices.Collect(s.All()); !slices.EqualFunc(got, want, time.Time.Equal) {
		t.Errorf("got %v\nwant %v", stamps(got), stamps(want))
	}
	for i := range want {
		if got := take(s, i+1); len(got) != i+1 {
			t.Errorf("stopping after %d gave %d", i+1, len(got))
		}
		if got := slices.Collect(s.After(want[i])); !slices.EqualFunc(got, want[i+1:], time.Time.Equal) {
			t.Errorf("After(%v) = %v", want[i], stamps(got))
		}
	}
	if got := s.Next(want[len(want)-1]); !got.IsZero() {
		t.Error(got)
	}

	// Without a rule the start is an occurrence. Fractions are dropped.
	s, err = Set{Start: at(24, 9).Add(5), RDates: []time.Time{at(25, 9).Add(7)}}.Series()
	if err != nil {
		t.Fatal(err)
	}
	if got := stamps(slices.Collect(s.All())); got != "[2026-12-24T09:00:00Z 2026-12-25T09:00:00Z]" {
		t.Error(got)
	}
	if got := s.Next(at(24, 9)); !got.Equal(at(25, 9)) {
		t.Error(got)
	}
}

func TestAllDay(t *testing.T) {
	saoPaulo := zoneOf(t, "America/Sao_Paulo")
	set, err := ParseSet("DTSTART;VALUE=DATE:20181103\nRRULE:FREQ=DAILY;COUNT=4;BYHOUR=9\nEXDATE;VALUE=DATE:20181105", saoPaulo)
	if err != nil {
		t.Fatal(err)
	}
	s, err := set.Series()
	if err != nil {
		t.Fatal(err)
	}
	// Midnight of November 4 does not exist there.
	want := "[2018-11-03T00:00:00-03:00 2018-11-04T01:00:00-02:00 2018-11-06T00:00:00-02:00]"
	if got := stamps(slices.Collect(s.All())); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	set.Rule.Freq, set.Rule.Count = Hourly, 0
	if _, err := set.Series(); err == nil {
		t.Error("an all-day set repeats hourly")
	}
}
