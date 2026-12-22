package dial

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

const setText = "DTSTART;TZID=America/New_York:20260131T090000\n" +
	"RRULE:FREQ=MONTHLY;BYMONTHDAY=-1\n" +
	"RDATE:20260215T140000Z,20260216T140000Z\n" +
	"EXDATE:20260630T130000Z"

func TestSetText(t *testing.T) {
	set, err := ParseSet(setText, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := set.Series()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, at := range take(s, 8) {
		got = append(got, at.Format("0102T15"))
	}
	if want := "0131T09 0215T09 0216T09 0228T09 0331T09 0430T09 0531T09 0731T09"; strings.Join(got, " ") != want {
		t.Errorf("%v, want %s", got, want)
	}
	if text, err := set.MarshalText(); err != nil || string(text) != setText {
		t.Errorf("%s\n%v", text, err)
	}

	// The same set as a calendar file may write it.
	other, err := ParseSet("exdate;tzid=\"America/New_York\":20260630T090000\r\nrdate;value=date-time;tzid=Europe/Berlin:\r\n 20260215T150000,2026\r\n\t0216T150000\r\n"+
		"dtstart;tzid=America/New_York:20260131T090000\r\nrrule:freq=monthly;bymonthday=-1\r\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if text, err := other.MarshalText(); err != nil || string(text) != setText {
		t.Errorf("%s\n%v", text, err)
	}

	for _, text := range []string{
		"DTSTART:20260131T090000Z",
		"DTSTART:20260131T090000Z\nEXDATE:20260131T090000Z",
		"DTSTART;VALUE=DATE:20260131\nRRULE:FREQ=WEEKLY\nRDATE;VALUE=DATE:20260215\nEXDATE;VALUE=DATE:20260207,20260214",
	} {
		var set Set
		if err := set.UnmarshalText([]byte(text)); err != nil {
			t.Errorf("%s: %v", text, err)
		} else if got, err := set.MarshalText(); err != nil || string(got) != text {
			t.Errorf("%s\ngave %s, %v", text, got, err)
		}
	}

	// Times without a zone are taken in the given one.
	shanghai := zoneOf(t, "Asia/Shanghai")
	set, err = ParseSet("DTSTART:20261224T090000", shanghai)
	if err != nil || !set.Start.Equal(time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC)) || set.Start.Location() != shanghai {
		t.Errorf("%v, %v", set.Start, err)
	}
}

func TestSetRejects(t *testing.T) {
	for _, s := range []string{
		"", "RRULE:FREQ=DAILY", "DTSTART", "DTSTART:", "DTSTART:20261224T090000", "DTSTART:20261224", "DTSTART:2026-12-24",
		"DTSTART;VALUE=DATE:20261224T090000Z", "DTSTART;TZID=UTC:20261224T090000Z", "DTSTART;TZID=UTC;VALUE=DATE:20261224",
		"DTSTART;TZID=Mars/Olympus:20261224T090000", "DTSTART;TZID=:20261224T090000", "DTSTART;TZID=Local:20261224T090000",
		"DTSTART;TZID=../../etc/passwd:20261224T090000", "DTSTART;TZID:20261224T090000",
		"DTSTART:20261224T090000Z,20261225T090000Z", "DTSTART:20261224T090000Z\nDTSTART:20261224T090000Z",
		"DTSTART:20261224T090000Z\nRRULE:FREQ=DAILY\nRRULE:FREQ=DAILY",
		"DTSTART:20261224T090000Z\nEXDATE;VALUE=DATE:20261224", "DTSTART;VALUE=DATE:20261224\nRDATE:20261224T090000Z",
		"DTSTART:20261224T090000Z\nEXDATE:20261224T090000", "DTSTART:20261224T090000Z\nEXDATE:20261224T090000Z,",
		"DTSTART:20261224T090000Z\nEXDATE:20261224T090000Z\nRDATE;VALUE=DATE:20261224",
		"\u017fTART:20261224T090000Z", strings.Repeat("x", MaxSetText+1),
	} {
		if set, err := ParseSet(s, nil); !errors.Is(err, ErrSet) || !set.Start.IsZero() {
			t.Errorf("%.80q: %v, %v", s, set, err)
		}
	}
	for _, s := range []string{
		"DTSTART:20261224T090000Z\nEXRULE:FREQ=DAILY", "SUMMARY:x", "DTSTART;X-A=1:20261224T090000Z", "DTSTART;VALUE=TIME:090000",
		"DTSTART:20261224T090000Z\nRDATE;VALUE=PERIOD:20261224T090000Z/PT1H", "DTSTART:20261224T090000Z\nRRULE;X-A=1:FREQ=DAILY",
	} {
		if _, err := ParseSet(s, nil); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%q: %v", s, err)
		}
	}
	if _, err := ParseSet("DTSTART:20261224T090000Z\nRRULE:FREQ=X", nil); !errors.Is(err, ErrRule) {
		t.Error(err)
	}
	set := Set{Start: time.Unix(0, 0)}
	if err := json.Unmarshal([]byte(`"x"`), &set); !errors.Is(err, ErrSet) || !set.Start.Equal(time.Unix(0, 0)) {
		t.Errorf("%v, %v", set, err)
	}
}

func TestSetMarshalRejects(t *testing.T) {
	newYork := zoneOf(t, "America/New_York")
	at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	for name, s := range map[string]Set{
		"no start":        {},
		"bad rule":        {Start: at, Rule: &Rule{}},
		"far date":        {Start: at, RDates: []time.Time{time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}},
		"nameless zone":   {Start: at.In(time.FixedZone("", 3600))},
		"unknown zone":    {Start: at.In(time.FixedZone("Office", 3600))},
		"misleading zone": {Start: at.In(time.FixedZone("Asia/Shanghai", 3600))},
		"local":           {Start: at.In(time.Local)},
		"second pass":     {Start: time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC).In(newYork)},
	} {
		if name == "local" && time.Local.String() != "Local" {
			continue
		}
		if text, err := s.MarshalText(); !errors.Is(err, ErrSet) && !errors.Is(err, ErrRule) {
			t.Errorf("%s: %s, %v", name, text, err)
		}
	}
	// Only the first pass of a repeated hour has a local form.
	first := Set{Start: time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC).In(newYork)}
	if text, err := first.MarshalText(); err != nil || string(text) != "DTSTART;TZID=America/New_York:20261101T013000" {
		t.Errorf("%s, %v", text, err)
	}
}

func TestSeriesCopiesTheSet(t *testing.T) {
	at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	set := Set{Start: at, Rule: &Rule{Freq: Daily, Count: 3, ByHour: []int{9}, BySetPos: []int{1}}, RDates: []time.Time{at.Add(time.Hour)}}
	s, err := set.Series()
	if err != nil {
		t.Fatal(err)
	}
	before := slices.Collect(s.All())
	set.Rule.ByHour[0], set.Rule.BySetPos[0], set.Rule.Count, set.RDates[0] = 1, 2, 1, at
	if after := slices.Collect(s.All()); !slices.Equal(before, after) {
		t.Errorf("%v became %v", before, after)
	}
}
