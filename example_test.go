package dial_test

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/luminyra/dial"
)

func location(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		log.Fatal(err)
	}
	return loc
}

func Example() {
	shanghai := location("Asia/Shanghai")

	// A subscription that starts on January 31 renews at each end of month.
	cycle, err := dial.NewCycle(dial.MustDate("2027-01-31").In(shanghai), 1, dial.Monthly)
	if err != nil {
		log.Fatal(err)
	}
	for p := range cycle.Periods(0) {
		if p.Index == 3 {
			break
		}
		fmt.Printf("period %d: %v to %v\n", p.Index, dial.DateOf(p.Start), dial.DateOf(p.End))
	}

	// The last working day of each month, as a calendar application writes it.
	rule, err := dial.ParseRule("FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1")
	if err != nil {
		log.Fatal(err)
	}
	payday, err := rule.Series(time.Date(2027, 1, 29, 10, 0, 0, 0, shanghai))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("payday:", payday.Next(time.Date(2027, 2, 1, 0, 0, 0, 0, shanghai)))

	// Quiet hours cross midnight.
	quiet, err := dial.NewWindow(dial.MustSpan("22:00-07:00"), shanghai)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("quiet until:", quiet.OpenUntil(time.Date(2027, 1, 31, 23, 15, 0, 0, shanghai)))
	// Output:
	// period 0: 2027-01-31 to 2027-02-28
	// period 1: 2027-02-28 to 2027-03-31
	// period 2: 2027-03-31 to 2027-04-30
	// payday: 2027-02-26 10:00:00 +0800 CST
	// quiet until: 2027-02-01 07:00:00 +0800 CST
}

func ExampleDate() {
	due, err := dial.ParseDate("2027-01-31")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(due.AddDays(30), due.AddMonths(1), due.Weekday())
	fmt.Println(due.Sub(dial.MustDate("2026-12-24")), "days after December 24")
	fmt.Println(due.In(location("America/New_York")))
	text, _ := json.Marshal(map[string]dial.Date{"due": due})
	fmt.Println(string(text))

	_, err = dial.ParseDate("2027-02-29")
	fmt.Println(err)
	// Output:
	// 2027-03-02 2027-02-28 Sunday
	// 38 days after December 24
	// 2027-01-31 00:00:00 -0500 EST
	// {"due":"2027-01-31"}
	// dial: invalid date: "2027-02-29", expected a date such as 2026-12-24
}

func ExampleCycle_PeriodAt() {
	anchor := time.Date(2024, 2, 29, 15, 30, 0, 0, time.UTC)
	cycle, err := dial.NewCycle(anchor, 1, dial.Yearly)
	if err != nil {
		log.Fatal(err)
	}
	p := cycle.PeriodAt(time.Date(2027, 12, 24, 0, 0, 0, 0, time.UTC))
	fmt.Println(p.Index, p.Start.Format(time.DateTime), "to", p.End.Format(time.DateTime))
	fmt.Println(p.Contains(p.Start), p.Contains(p.End))
	// Output:
	// 3 2027-02-28 15:30:00 to 2028-02-29 15:30:00
	// true false
}

func ExampleRule() {
	rule := dial.Rule{
		Freq:  dial.Monthly,
		ByDay: []dial.WeekdayNum{dial.Nth(2, time.Tuesday), dial.Nth(-1, time.Friday)},
		Until: dial.UntilDate(dial.MustDate("2027-02-28")),
	}
	fmt.Println(rule)
	series, err := rule.Series(time.Date(2027, 1, 1, 9, 0, 0, 0, location("Europe/Berlin")))
	if err != nil {
		log.Fatal(err)
	}
	for t := range series.All() {
		fmt.Println(t.Format(time.RFC1123))
	}
	// Output:
	// FREQ=MONTHLY;UNTIL=20270228;BYDAY=2TU,-1FR
	// Tue, 12 Jan 2027 09:00:00 CET
	// Fri, 29 Jan 2027 09:00:00 CET
	// Tue, 09 Feb 2027 09:00:00 CET
	// Fri, 26 Feb 2027 09:00:00 CET
}

func ExampleParseSet() {
	set, err := dial.ParseSet(`DTSTART;TZID=America/New_York:20270301T090000
RRULE:FREQ=WEEKLY;BYDAY=MO
EXDATE;TZID=America/New_York:20270308T090000
RDATE;TZID=America/New_York:20270309T140000`, nil)
	if err != nil {
		log.Fatal(err)
	}
	series, err := set.Series()
	if err != nil {
		log.Fatal(err)
	}
	from := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	for t := range series.Between(from, from.AddDate(0, 0, 21)) {
		fmt.Println(t)
	}
	// Output:
	// 2027-03-01 09:00:00 -0500 EST
	// 2027-03-09 14:00:00 -0500 EST
	// 2027-03-15 09:00:00 -0400 EDT
}

func ExampleCalendar() {
	// The dates of a longer holiday in mainland China: October 10, a Saturday,
	// is worked. Load the list from a file or a table that you maintain.
	const list = `{
		"holidays": ["2026-10-01", "2026-10-02", "2026-10-05", "2026-10-06", "2026-10-07"],
		"workdays": ["2026-10-10"]
	}`
	var days dial.Days
	if err := json.Unmarshal([]byte(list), &days); err != nil {
		log.Fatal(err)
	}
	calendar, err := dial.NewCalendar(days)
	if err != nil {
		log.Fatal(err)
	}
	trade := dial.MustDate("2026-09-30")
	fmt.Println("T+1:", calendar.Add(trade, 1))
	fmt.Println("T+3:", calendar.Add(trade, 3))
	fmt.Println("business days in October:", calendar.Count(dial.MustDate("2026-10-01"), dial.MustDate("2026-11-01")))
	// Output:
	// T+1: 2026-10-08
	// T+3: 2026-10-10
	// business days in October: 18
}

func ExampleWindow() {
	batch, err := dial.NewWindow(dial.MustSpan("01:00-05:00"), location("America/New_York"))
	if err != nil {
		log.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	start := batch.NextOpen(now)
	fmt.Println(batch.Open(now), batch.OpenUntil(now).IsZero())
	fmt.Println(start, "to", batch.OpenUntil(start))
	// Output:
	// false true
	// 2026-12-25 01:00:00 -0500 EST to 2026-12-25 05:00:00 -0500 EST
}

func ExampleHours() {
	calendar, err := dial.NewCalendar(dial.Days{Holidays: []dial.Date{dial.MustDate("2026-12-25")}})
	if err != nil {
		log.Fatal(err)
	}
	support, err := dial.NewHours(dial.Schedule{
		Week:     dial.MondayToFriday(dial.MustSpan("09:00-12:00"), dial.MustSpan("13:00-18:00")),
		Location: location("Europe/Berlin"),
		Calendar: calendar,
	})
	if err != nil {
		log.Fatal(err)
	}
	// A ticket opened on Thursday afternoon, to be answered in four hours.
	opened := time.Date(2026, 12, 24, 16, 30, 0, 0, location("Europe/Berlin"))
	due, err := support.Add(opened, 4*time.Hour)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("due:", due)
	fmt.Println("used by Monday 10:00:", support.Between(opened, time.Date(2026, 12, 28, 10, 0, 0, 0, location("Europe/Berlin"))))
	// Output:
	// due: 2026-12-28 11:30:00 +0100 CET
	// used by Monday 10:00: 2h30m0s
}
