package dial

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"
)

func TestDateParsing(t *testing.T) {
	for _, s := range []string{"0001-01-01", "2024-02-29", "2000-02-29", "9999-12-31"} {
		if d, err := ParseDate(s); err != nil || d.String() != s {
			t.Errorf("ParseDate(%q) = %v, %v", s, d, err)
		}
	}
	for _, s := range []string{
		"", "2023-02-29", "1900-02-29", "2026-04-31", "2026-13-01", "2026-00-10", "2026-01-00", "0000-01-01",
		"2026-1-01", "2026/01/01", "+026-01-01", "2026-01-01T00:00:00Z", "2026-01-0a", "２026-01-01", " 2026-01-1",
	} {
		if d, err := ParseDate(s); !errors.Is(err, ErrDate) || !d.IsZero() {
			t.Errorf("ParseDate(%q) = %v, %v", s, d, err)
		}
	}
	for _, c := range [][3]int{{2026, 2, 30}, {0, 1, 1}, {10000, 1, 1}, {2026, 0, 1}, {2026, 13, 1}, {2026, 1, 0}} {
		if _, err := NewDate(c[0], time.Month(c[1]), c[2]); !errors.Is(err, ErrDate) {
			t.Errorf("NewDate(%v): %v", c, err)
		}
	}
	mustPanic(t, func() { MustDate("tomorrow") })
}

func mustPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	f()
}

func TestDateArithmetic(t *testing.T) {
	d := MustDate("2024-01-31")
	for _, c := range []struct {
		got  Date
		want string
	}{
		{d.AddDays(1), "2024-02-01"},
		{d.AddDays(-31), "2023-12-31"},
		{d.AddMonths(1), "2024-02-29"},
		{d.AddMonths(13), "2025-02-28"},
		{d.AddMonths(-2), "2023-11-30"},
		{d.AddMonths(-13), "2022-12-31"},
		{MustDate("2024-02-29").AddYears(1), "2025-02-28"},
		{MustDate("2024-02-29").AddYears(-4), "2020-02-29"},
	} {
		if c.got.String() != c.want {
			t.Errorf("got %v, want %s", c.got, c.want)
		}
	}
	a, b := MustDate("2026-12-24"), MustDate("2027-01-01")
	if b.Sub(a) != 8 || a.Sub(b) != -8 || !a.Before(b) || a.After(b) || !b.After(a) ||
		a.Compare(b) != -1 || b.Compare(a) != 1 || a.Compare(a) != 0 {
		t.Error("wrong comparison")
	}
	if y, m, n := a.Date(); y != 2026 || m != 12 || n != 24 || a.Year() != y || a.Month() != m || a.Day() != n ||
		a.Weekday() != time.Thursday {
		t.Error("wrong fields")
	}
	if !DateOf(time.Time{}).IsZero() || a.IsZero() {
		t.Error("the zero Date is not the date of the zero Time")
	}
	// Any count is safe, if not useful.
	for _, n := range []int{math.MaxInt, math.MinInt} {
		_ = d.AddDays(n).String()
		_ = d.AddMonths(n).String()
		_ = d.AddYears(n).String()
	}
}

func TestDateEncoding(t *testing.T) {
	type row struct {
		Due  Date         `json:"due"`
		None Date         `json:"none,omitzero"`
		By   map[Date]int `json:"by"`
	}
	in := row{Due: MustDate("2026-12-24"), By: map[Date]int{MustDate("2026-01-01"): 1}}
	text, err := json.Marshal(in)
	if want := `{"due":"2026-12-24","by":{"2026-01-01":1}}`; err != nil || string(text) != want {
		t.Fatalf("%s, %v", text, err)
	}
	var out row
	if err := json.Unmarshal(text, &out); err != nil || out.Due != in.Due || out.By[MustDate("2026-01-01")] != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	if err := json.Unmarshal([]byte(`{"due":"2026-02-30"}`), &out); !errors.Is(err, ErrDate) || out.Due != in.Due {
		t.Errorf("%v, %v", out.Due, err)
	}
	far := MustDate("9999-12-31").AddDays(1)
	if _, err := far.MarshalText(); !errors.Is(err, ErrDate) {
		t.Error(err)
	}
	if _, err := far.Value(); !errors.Is(err, ErrDate) {
		t.Error(err)
	}
}

func TestDateSQL(t *testing.T) {
	want := MustDate("2026-12-24")
	if v, err := want.Value(); v != "2026-12-24" || err != nil {
		t.Errorf("%v, %v", v, err)
	}
	for _, src := range []any{
		"2026-12-24", []byte("2026-12-24"),
		time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 24, 0, 0, 0, 0, time.FixedZone("", 14*3600)),
	} {
		var d Date
		if err := d.Scan(src); err != nil || d != want {
			t.Errorf("Scan(%v) = %v, %v", src, d, err)
		}
	}
	for _, src := range []any{nil, 42, "0000-00-00", []byte("x"), time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)} {
		d := want
		if err := d.Scan(src); !errors.Is(err, ErrDate) || d != want {
			t.Errorf("Scan(%v) = %v, %v", src, d, err)
		}
	}
	var null sql.Null[Date]
	if err := null.Scan(nil); err != nil || null.Valid {
		t.Errorf("%+v, %v", null, err)
	}
	if err := null.Scan("2026-12-24"); err != nil || !null.Valid || null.V != want {
		t.Errorf("%+v, %v", null, err)
	}
}

func TestDateIn(t *testing.T) {
	for _, c := range []struct {
		zone, date string
		clock      Clock
		want       string
	}{
		{"Asia/Shanghai", "2026-12-24", 0, "2026-12-24T00:00:00+08:00"},
		{"Asia/Shanghai", "2026-12-24", dayMinutes, "2026-12-25T00:00:00+08:00"},
		{"America/New_York", "2026-03-08", 2*60 + 30, "2026-03-08T03:00:00-04:00"},
		{"America/New_York", "2026-11-01", 60 + 30, "2026-11-01T01:30:00-04:00"},
		{"Europe/Berlin", "2026-10-25", 2*60 + 30, "2026-10-25T02:30:00+02:00"},
		{"America/Sao_Paulo", "2018-11-04", 0, "2018-11-04T01:00:00-02:00"},
		{"Pacific/Apia", "2011-12-30", 12 * 60, "2011-12-31T00:00:00+14:00"},
	} {
		loc := zoneOf(t, c.zone)
		d := MustDate(c.date)
		if got := d.At(c.clock, loc).Format(time.RFC3339); got != c.want {
			t.Errorf("%s %s %v: %s, want %s", c.zone, c.date, c.clock, got, c.want)
		}
		if c.clock == 0 && !d.In(loc).Equal(d.At(0, loc)) {
			t.Error("In differs from At(0)")
		}
	}
}
