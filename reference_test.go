package dial

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// utc parses a time in the basic format of RFC 5545.
func utc(t testing.TB, s string) time.Time {
	t.Helper()
	at, err := time.Parse("20060102T150405", strings.TrimSuffix(s, "Z"))
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func mustSeries(t testing.TB, start time.Time, rule string) *Series {
	t.Helper()
	r, err := ParseRule(rule)
	if err != nil {
		t.Fatalf("%s: %v", rule, err)
	}
	s, err := r.Series(start)
	if err != nil {
		t.Fatalf("%s: %v", rule, err)
	}
	return s
}

func take(s *Series, n int) []time.Time {
	var out []time.Time
	for t := range s.All() {
		if len(out) == n {
			break
		}
		out = append(out, t)
	}
	return out
}

// TestDateutilVectors compares rules with occurrences recorded from
// python-dateutil, and Next with the same list.
func TestDateutilVectors(t *testing.T) {
	data, err := os.ReadFile("testdata/dateutil.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rules := 0
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		rules++
		fields := strings.Split(strings.TrimSpace(line), "\t")
		start, rule := utc(t, fields[0]), fields[1]
		list, more := strings.CutSuffix(fields[2], "+")
		var want []time.Time
		for s := range strings.SplitSeq(strings.TrimSuffix(list, "."), ",") {
			if s != "" {
				want = append(want, utc(t, s))
			}
		}
		s := mustSeries(t, start, rule)
		got := take(s, 13)
		if (len(got) == 13) != more || !slices.EqualFunc(got[:min(12, len(got))], want, time.Time.Equal) {
			t.Errorf("%s %s\n got %v\nwant %v, more %v", fields[0], rule, got, want, more)
			continue
		}
		// Next starts its search near its argument instead of at the start.
		at := start.Add(-time.Second)
		for i, w := range want {
			if next := s.Next(at); !next.Equal(w) {
				t.Errorf("%s %s: Next(%v) = %v, want %v", fields[0], rule, at, next, w)
				break
			}
			if before := w.Add(-time.Second); i > 0 && before.After(at) {
				if next := s.Next(before); !next.Equal(w) {
					t.Errorf("%s %s: Next(%v) = %v, want %v", fields[0], rule, before, next, w)
				}
			}
			at = w
		}
	}
	if rules < 1000 {
		t.Fatalf("only %d rules", rules)
	}
}
