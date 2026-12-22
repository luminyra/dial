package dial

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRuleText(t *testing.T) {
	for _, c := range []struct{ in, out string }{
		{"FREQ=DAILY", "FREQ=DAILY"},
		{"freq=weekly;byday=mo,we;wkst=su", "FREQ=WEEKLY;BYDAY=MO,WE;WKST=SU"},
		{"COUNT=3;INTERVAL=1;FREQ=MONTHLY;BYDAY=+1MO,-1FR", "FREQ=MONTHLY;COUNT=3;BYDAY=1MO,-1FR"},
		{"FREQ=YEARLY;INTERVAL=2;UNTIL=20261224;BYMONTH=01,12;BYMONTHDAY=+5,-05", "FREQ=YEARLY;INTERVAL=2;UNTIL=20261224;BYMONTH=1,12;BYMONTHDAY=5,-5"},
		{"FREQ=YEARLY;UNTIL=20261224T080000;BYWEEKNO=-1", "FREQ=YEARLY;UNTIL=20261224T080000;BYWEEKNO=-1"},
		{"FREQ=SECONDLY;UNTIL=20261224T235960Z;BYYEARDAY=366;BYSETPOS=1", "FREQ=SECONDLY;UNTIL=20261224T235959Z;BYYEARDAY=366;BYSETPOS=1"},
		{"FREQ=HOURLY;BYHOUR=0,23;BYMINUTE=59;BYSECOND=60", "FREQ=HOURLY;BYHOUR=0,23;BYMINUTE=59;BYSECOND=60"},
		{"FREQ=MINUTELY", "FREQ=MINUTELY"},
	} {
		r, err := ParseRule(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		if r.String() != c.out {
			t.Errorf("%s: %s, want %s", c.in, r, c.out)
		}
		if again, err := ParseRule(c.out); err != nil || again.String() != c.out {
			t.Errorf("%s: %v, %v", c.out, again, err)
		}
	}
}

func TestRuleRejects(t *testing.T) {
	for _, s := range []string{
		"", "FREQ", "FREQ=", "FREQ=FORTNIGHTLY", "INTERVAL=2", "FREQ=DAILY;", "FREQ=DAILY;;COUNT=1", "FREQ=DAILY;FREQ=DAILY",
		"FREQ=" + strings.Repeat("X", 100), "FREQ=DAILY;INTERVAL=0", "FREQ=DAILY;INTERVAL=-1", "FREQ=DAILY;INTERVAL=1000000000",
		"FREQ=DAILY;INTERVAL=99999999999999999999", "FREQ=DAILY;INTERVAL=200000000",
		"FREQ=DAILY;COUNT=0", "FREQ=DAILY;COUNT=100001", "FREQ=DAILY;COUNT=1;UNTIL=20261224",
		"FREQ=DAILY;UNTIL=20260230", "FREQ=DAILY;UNTIL=2026-12-24", "FREQ=DAILY;UNTIL=20261224T250000Z", "FREQ=DAILY;UNTIL=20261224X080000Z",
		"FREQ=DAILY;UNTIL=20261224T080000+", "FREQ=DAILY;UNTIL=20261224T08000aZ", "FREQ=DAILY;UNTIL=2026122a",
		"FREQ=DAILY;BYMONTH=0", "FREQ=DAILY;BYMONTH=13", "FREQ=DAILY;BYMONTH=-1", "FREQ=DAILY;BYMONTH=1,", "FREQ=DAILY;BYMONTH=001",
		"FREQ=DAILY;BYMONTHDAY=0", "FREQ=DAILY;BYMONTHDAY=32", "FREQ=DAILY;BYMONTHDAY=-32", "FREQ=DAILY;BYMONTHDAY=--1",
		"FREQ=DAILY;BYHOUR=24", "FREQ=DAILY;BYHOUR=-1", "FREQ=DAILY;BYMINUTE=60", "FREQ=DAILY;BYSECOND=61", "FREQ=DAILY;BYSECOND=+1",
		"FREQ=YEARLY;BYYEARDAY=367", "FREQ=YEARLY;BYYEARDAY=0", "FREQ=YEARLY;BYWEEKNO=54", "FREQ=YEARLY;BYWEEKNO=0",
		"FREQ=YEARLY;BYDAY=0MO", "FREQ=YEARLY;BYDAY=54MO", "FREQ=YEARLY;BYDAY=XX", "FREQ=YEARLY;BYDAY=M", "FREQ=YEARLY;BYDAY=MO,,TU",
		"FREQ=YEARLY;BYDAY=001MO", "FREQ=YEARLY;WKST=XX", "FREQ=YEARLY;BYSETPOS=1", "FREQ=YEARLY;BYSETPOS=0;BYMONTH=1", "FREQ=YEARLY;BYSETPOS=367;BYMONTH=1",
		// Combinations that the RFC forbids.
		"FREQ=WEEKLY;BYDAY=1MO", "FREQ=DAILY;BYDAY=1MO", "FREQ=YEARLY;BYDAY=1MO;BYWEEKNO=1", "FREQ=MONTHLY;BYWEEKNO=1",
		"FREQ=MONTHLY;BYYEARDAY=1", "FREQ=WEEKLY;BYYEARDAY=1", "FREQ=DAILY;BYYEARDAY=1", "FREQ=WEEKLY;BYMONTHDAY=1",
		"FREQ=DA\u0131LY", "FREQ=DAILY;W\u212aST=MO", "FREQ=DAILY\n", strings.Repeat("FREQ=DAILY;", MaxRuleText),
	} {
		r, err := ParseRule(s)
		if !errors.Is(err, ErrRule) || r != nil {
			t.Errorf("%.80q: %v, %v", s, r, err)
		}
		if err != nil && len(err.Error()) > 300 {
			t.Errorf("%.80q: long error", s)
		}
	}
	for _, s := range []string{"FREQ=DAILY;X-FOO=1", "FREQ=YEARLY;RSCALE=CHINESE", "FREQ=MONTHLY;SKIP=BACKWARD", "FREQ=YEARLY;BYEASTER=0", "RRULE:FREQ=DAILY"} {
		if _, err := ParseRule(s); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestRuleValues(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	for name, r := range map[string]Rule{
		"zero":          {},
		"freq":          {Freq: 99},
		"interval":      {Freq: Daily, Interval: -1},
		"huge interval": {Freq: Daily, Interval: math.MaxInt},
		"count":         {Freq: Daily, Count: -1},
		"until":         {Freq: Daily, Until: UntilTime(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC))},
		"until date":    {Freq: Daily, Until: UntilDate(Date{-1})},
		"month":         {Freq: Daily, ByMonth: []time.Month{13}},
		"weekday":       {Freq: Weekly, ByDay: OnDays(7)},
		"nth":           {Freq: Monthly, ByDay: []WeekdayNum{Nth(math.MinInt, time.Monday)}},
		"hour":          {Freq: Daily, ByHour: []int{math.MinInt}},
		"week start":    {Freq: Weekly, WeekStart: new(time.Weekday(9))},
	} {
		if err := r.Validate(); !errors.Is(err, ErrRule) {
			t.Errorf("%s: Validate: %v", name, err)
		}
		if _, err := r.MarshalText(); !errors.Is(err, ErrRule) {
			t.Errorf("%s: MarshalText: %v", name, err)
		}
		if _, err := r.Series(now); !errors.Is(err, ErrRule) {
			t.Errorf("%s: Series: %v", name, err)
		}
		_ = r.String()
	}
	r := Rule{
		Freq: Monthly, Interval: 2, Until: UntilTime(now.In(time.FixedZone("", 3600))), ByDay: append(OnDays(time.Monday), Nth(-1, time.Friday)),
		WeekStart: new(time.Sunday),
	}
	const text = "FREQ=MONTHLY;INTERVAL=2;UNTIL=20261224T090000Z;BYDAY=MO,-1FR;WKST=SU"
	if r.String() != text {
		t.Error(r)
	}
	if u := UntilDate(MustDate("2026-12-24")); u.String() != "20261224" || u.IsZero() || (Until{}).String() != "" {
		t.Error(u)
	}
	// The JSON form is text also when the rule is a plain field.
	type event struct {
		Rule Rule `json:"rule"`
	}
	data, err := json.Marshal(event{r})
	if err != nil || string(data) != `{"rule":"`+text+`"}` {
		t.Fatalf("%s, %v", data, err)
	}
	var out event
	if err := json.Unmarshal(data, &out); err != nil || !reflect.DeepEqual(out.Rule, r) {
		t.Errorf("%+v, %v", out, err)
	}
	if err := json.Unmarshal([]byte(`{"rule":"FREQ=X"}`), &out); !errors.Is(err, ErrRule) || !reflect.DeepEqual(out.Rule, r) {
		t.Errorf("%+v, %v", out, err)
	}
}
