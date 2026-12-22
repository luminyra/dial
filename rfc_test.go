package dial

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// zoneOf loads a time zone.
func zoneOf(t testing.TB, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// expand turns the notation of the RFC, such as "1997 Sep 2-4,9; Oct 1", into
// days at nine o'clock.
func expand(t *testing.T, text string, loc *time.Location) []string {
	t.Helper()
	var out []string
	var year int
	var month time.Month
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
		return n
	}
	for word := range strings.FieldsSeq(strings.ReplaceAll(text, ";", " ")) {
		if m, err := time.Parse("Jan", word); err == nil {
			month = m.Month()
			continue
		}
		if len(word) == 4 && !strings.ContainsAny(word, ",-") {
			year = number(word)
			continue
		}
		for item := range strings.SplitSeq(word, ",") {
			from, to, ranged := strings.Cut(item, "-")
			if !ranged {
				to = from
			}
			for d := number(from); d <= number(to); d++ {
				out = append(out, time.Date(year, month, d, 9, 0, 0, 0, loc).Format(time.RFC3339))
			}
		}
	}
	return out
}

// TestRFC5545Examples covers every example of section 3.8.5.3 of the RFC, in
// order. A trailing "..." stands for a rule that goes on.
func TestRFC5545Examples(t *testing.T) {
	loc := zoneOf(t, "America/New_York")
	for _, c := range []struct{ start, rule, want string }{
		{"19970902", "FREQ=DAILY;COUNT=10", "1997 Sep 2-11"},
		{"19970902", "FREQ=DAILY;UNTIL=19971224T000000Z", "1997 Sep 2-30; Oct 1-31; Nov 1-30; Dec 1-23"},
		{"19970902", "FREQ=DAILY;INTERVAL=2", "1997 Sep 2,4,6,8,10,12,14,16,18,20,22,24,26,28,30; Oct 2,4,6,8,10,12,14,16,18,20,22,24,26,28,30; Nov 1,3,5,7,9,11,13,15,17,19,21,23,25,27,29; Dec 1,3 ..."},
		{"19970902", "FREQ=DAILY;INTERVAL=10;COUNT=5", "1997 Sep 2,12,22; Oct 2,12"},
		{"19980101", "FREQ=YEARLY;UNTIL=20000131T140000Z;BYMONTH=1;BYDAY=SU,MO,TU,WE,TH,FR,SA", "1998 Jan 1-31; 1999 Jan 1-31; 2000 Jan 1-31"},
		{"19980101", "FREQ=DAILY;UNTIL=20000131T140000Z;BYMONTH=1", "1998 Jan 1-31; 1999 Jan 1-31; 2000 Jan 1-31"},
		{"19970902", "FREQ=WEEKLY;COUNT=10", "1997 Sep 2,9,16,23,30; Oct 7,14,21,28; Nov 4"},
		{"19970902", "FREQ=WEEKLY;UNTIL=19971224T000000Z", "1997 Sep 2,9,16,23,30; Oct 7,14,21,28; Nov 4,11,18,25; Dec 2,9,16,23"},
		{"19970902", "FREQ=WEEKLY;INTERVAL=2;WKST=SU", "1997 Sep 2,16,30; Oct 14,28; Nov 11,25; Dec 9,23; 1998 Jan 6,20; Feb 3,17 ..."},
		{"19970902", "FREQ=WEEKLY;UNTIL=19971007T000000Z;WKST=SU;BYDAY=TU,TH", "1997 Sep 2,4,9,11,16,18,23,25,30; Oct 2"},
		{"19970902", "FREQ=WEEKLY;COUNT=10;WKST=SU;BYDAY=TU,TH", "1997 Sep 2,4,9,11,16,18,23,25,30; Oct 2"},
		{"19970901", "FREQ=WEEKLY;INTERVAL=2;UNTIL=19971224T000000Z;WKST=SU;BYDAY=MO,WE,FR", "1997 Sep 1,3,5,15,17,19,29; Oct 1,3,13,15,17,27,29,31; Nov 10,12,14,24,26,28; Dec 8,10,12,22"},
		{"19970902", "FREQ=WEEKLY;INTERVAL=2;COUNT=8;WKST=SU;BYDAY=TU,TH", "1997 Sep 2,4,16,18,30; Oct 2,14,16"},
		{"19970905", "FREQ=MONTHLY;COUNT=10;BYDAY=1FR", "1997 Sep 5; Oct 3; Nov 7; Dec 5; 1998 Jan 2; Feb 6; Mar 6; Apr 3; May 1; Jun 5"},
		{"19970905", "FREQ=MONTHLY;UNTIL=19971224T000000Z;BYDAY=1FR", "1997 Sep 5; Oct 3; Nov 7; Dec 5"},
		{"19970907", "FREQ=MONTHLY;INTERVAL=2;COUNT=10;BYDAY=1SU,-1SU", "1997 Sep 7,28; Nov 2,30; 1998 Jan 4,25; Mar 1,29; May 3,31"},
		{"19970922", "FREQ=MONTHLY;COUNT=6;BYDAY=-2MO", "1997 Sep 22; Oct 20; Nov 17; Dec 22; 1998 Jan 19; Feb 16"},
		{"19970928", "FREQ=MONTHLY;BYMONTHDAY=-3", "1997 Sep 28; Oct 29; Nov 28; Dec 29; 1998 Jan 29; Feb 26 ..."},
		{"19970902", "FREQ=MONTHLY;COUNT=10;BYMONTHDAY=2,15", "1997 Sep 2,15; Oct 2,15; Nov 2,15; Dec 2,15; 1998 Jan 2,15"},
		{"19970930", "FREQ=MONTHLY;COUNT=10;BYMONTHDAY=1,-1", "1997 Sep 30; Oct 1,31; Nov 1,30; Dec 1,31; 1998 Jan 1,31; Feb 1"},
		{"19970910", "FREQ=MONTHLY;INTERVAL=18;COUNT=10;BYMONTHDAY=10,11,12,13,14,15", "1997 Sep 10-15; 1999 Mar 10-13"},
		{"19970902", "FREQ=MONTHLY;INTERVAL=2;BYDAY=TU", "1997 Sep 2,9,16,23,30; Nov 4,11,18,25; 1998 Jan 6,13,20,27; Mar 3,10,17,24,31 ..."},
		{"19970610", "FREQ=YEARLY;COUNT=10;BYMONTH=6,7", "1997 Jun 10; Jul 10; 1998 Jun 10; Jul 10; 1999 Jun 10; Jul 10; 2000 Jun 10; Jul 10; 2001 Jun 10; Jul 10"},
		{"19970310", "FREQ=YEARLY;INTERVAL=2;COUNT=10;BYMONTH=1,2,3", "1997 Mar 10; 1999 Jan 10; Feb 10; Mar 10; 2001 Jan 10; Feb 10; Mar 10; 2003 Jan 10; Feb 10; Mar 10"},
		{"19970101", "FREQ=YEARLY;INTERVAL=3;COUNT=10;BYYEARDAY=1,100,200", "1997 Jan 1; Apr 10; Jul 19; 2000 Jan 1; Apr 9; Jul 18; 2003 Jan 1; Apr 10; Jul 19; 2006 Jan 1"},
		{"19970519", "FREQ=YEARLY;BYDAY=20MO", "1997 May 19; 1998 May 18; 1999 May 17 ..."},
		{"19970512", "FREQ=YEARLY;BYWEEKNO=20;BYDAY=MO", "1997 May 12; 1998 May 11; 1999 May 17 ..."},
		{"19970313", "FREQ=YEARLY;BYMONTH=3;BYDAY=TH", "1997 Mar 13,20,27; 1998 Mar 5,12,19,26; 1999 Mar 4,11,18,25 ..."},
		{"19970605", "FREQ=YEARLY;BYDAY=TH;BYMONTH=6,7,8", "1997 Jun 5,12,19,26; Jul 3,10,17,24,31; Aug 7,14,21,28; 1998 Jun 4,11,18,25; Jul 2,9,16,23,30; Aug 6,13,20,27; 1999 Jun 3,10,17,24; Jul 1,8,15,22,29; Aug 5,12,19,26 ..."},
		// The RFC removes the start with an EXDATE. Here it is no occurrence
		// in the first place, since it is not a Friday; see the next test.
		{"19970902", "FREQ=MONTHLY;BYDAY=FR;BYMONTHDAY=13", "1998 Feb 13; Mar 13; Nov 13; 1999 Aug 13; 2000 Oct 13 ..."},
		{"19970913", "FREQ=MONTHLY;BYDAY=SA;BYMONTHDAY=7,8,9,10,11,12,13", "1997 Sep 13; Oct 11; Nov 8; Dec 13; 1998 Jan 10; Feb 7; Mar 7; Apr 11; May 9; Jun 13 ..."},
		{"19961105", "FREQ=YEARLY;INTERVAL=4;BYMONTH=11;BYDAY=TU;BYMONTHDAY=2,3,4,5,6,7,8", "1996 Nov 5; 2000 Nov 7; 2004 Nov 2 ..."},
		{"19970904", "FREQ=MONTHLY;COUNT=3;BYDAY=TU,WE,TH;BYSETPOS=3", "1997 Sep 4; Oct 7; Nov 6"},
		{"19970929", "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-2", "1997 Sep 29; Oct 30; Nov 27; Dec 30; 1998 Jan 29; Feb 26; Mar 30 ..."},
		{"19970805", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=MO", "1997 Aug 5,10,19,24"},
		{"19970805", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=SU", "1997 Aug 5,17,19,31"},
		{"20070115", "FREQ=MONTHLY;BYMONTHDAY=15,30;COUNT=5", "2007 Jan 15,30; Feb 15; Mar 15,30"},
	} {
		text, more := strings.CutSuffix(c.want, " ...")
		want := expand(t, text, loc)
		start := utc(t, c.start+"T000000")
		s := mustSeries(t, DateOf(start).At(9*60, loc), c.rule)
		var got []string
		for _, at := range take(s, len(want)+1) {
			got = append(got, at.Format(time.RFC3339))
		}
		if (len(got) > len(want)) != more || fmt.Sprint(got[:min(len(got), len(want))]) != fmt.Sprint(want) {
			t.Errorf("%s %s\n got %v\nwant %v, more %v", c.start, c.rule, got, want, more)
		}
	}

	// The examples with several times a day.
	var every20 string
	for h := 9; h <= 16; h++ {
		every20 += fmt.Sprintf("%02d:00 %02d:20 %02d:40 ", h, h, h)
	}
	every20 = strings.TrimSpace(every20 + every20)
	for _, c := range []struct{ rule, want string }{
		// The RFC prints UNTIL=19970902T170000Z, which is 13:00 in New York and
		// does not give the 15:00 that it lists. An erratum corrects it.
		{"FREQ=HOURLY;INTERVAL=3;UNTIL=19970902T210000Z", "09:00 12:00 15:00"},
		{"FREQ=HOURLY;INTERVAL=3;UNTIL=19970902T170000Z", "09:00 12:00"},
		{"FREQ=MINUTELY;INTERVAL=15;COUNT=6", "09:00 09:15 09:30 09:45 10:00 10:15"},
		{"FREQ=MINUTELY;INTERVAL=90;COUNT=4", "09:00 10:30 12:00 13:30"},
		{"FREQ=DAILY;BYHOUR=9,10,11,12,13,14,15,16;BYMINUTE=0,20,40", every20},
		{"FREQ=MINUTELY;INTERVAL=20;BYHOUR=9,10,11,12,13,14,15,16", every20},
	} {
		s := mustSeries(t, time.Date(1997, 9, 2, 9, 0, 0, 0, loc), c.rule)
		var got []string
		for _, at := range take(s, 48) {
			if day := 2 + len(got)/24; at.Day() != day {
				t.Errorf("%s: %v is not on day %d", c.rule, at, day)
			}
			got = append(got, at.Format("15:04"))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %v", c.rule, got, c.want)
		}
	}
}

// TestRFC5545Evaluation covers the example of section 3.3.10.
func TestRFC5545Evaluation(t *testing.T) {
	set, err := ParseSet("DTSTART;TZID=America/New_York:19970105T083000\r\n"+
		"RRULE:FREQ=YEARLY;INTERVAL=2;BYMONTH=1;BYDAY=SU;BYHOUR=8,9;\r\n BYMINUTE=30\r\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := set.Series()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, at := range take(s, 10) {
		got = append(got, at.Format("2006-01-02T15:04"))
	}
	want := "[1997-01-05T08:30 1997-01-05T09:30 1997-01-12T08:30 1997-01-12T09:30 1997-01-19T08:30 " +
		"1997-01-19T09:30 1997-01-26T08:30 1997-01-26T09:30 1999-01-03T08:30 1999-01-03T09:30]"
	if fmt.Sprint(got) != want {
		t.Errorf("got %v\nwant %v", got, want)
	}
}
