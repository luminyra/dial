<img align="right" src="https://images.luminyra.dev/luminyra/github/dial/logo-v6.webp" alt="A brass sundial and its shadow." width="96" height="96">

# dial

[![Go Reference](https://pkg.go.dev/badge/github.com/luminyra/dial.svg)](https://pkg.go.dev/github.com/luminyra/dial)
[![CI](https://github.com/luminyra/dial/actions/workflows/ci.yml/badge.svg)](https://github.com/luminyra/dial/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/luminyra/dial)](https://goreportcard.com/report/github.com/luminyra/dial)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/doc/devel/release)

dial does calendar arithmetic for business rules: when a subscription renews, when a meeting recurs, which day is T+2, whether it is quiet hours, and when a ticket is overdue. Like the sundial it is named after, it tells what time means in a place. It has nothing to do with dialing a network connection.

- **Dates and billing periods.** A `Date` has no time and no zone. A `Cycle` computes every period from its anchor, so a subscription from January 31 renews on February 28 and then on March 31.
- **Recurrence rules.** The complete `RRULE` grammar of RFC 5545, with `EXDATE` and `RDATE`, evaluated lazily. Rules may come from users: input is limited in size, nothing is ignored silently, and every search ends.
- **Business days.** Count T+n with your own list of holidays and extra working days, including weekends that a government turns into working days.
- **Daily windows and working hours.** Windows may cross midnight. Working hours give the elapsed time between two instants and the instant at which a deadline falls.
- **Clock changes.** Daylight saving time follows two documented rules in every part, tested minute by minute around changes of an hour, half an hour and a whole day.

<p align="center"><img src="https://images.luminyra.dev/luminyra/github/dial/cover.webp" alt="A brass sundial on a stone slab casts a long blue shadow." width="640"></p>

## Contents

- [When to use it](#when-to-use-it) · [Install](#install) · [Getting started](#getting-started)
- [Common tasks](#common-tasks) · [How it works](#how-it-works) · [API at a glance](#api-at-a-glance) · [Development](#development)

## When to use it

Use dial when a rule is stated in terms of the calendar and package `time` leaves the hard part to you: `AddDate(0, 1, 0)` turns January 31 into March 3, and adding 24 hours is not a day when the clocks change.

Do not use it for:

- **Running jobs at a time.** dial says when; a scheduler such as [tick](https://github.com/luminyra/tick) runs something then. A `*dial.Series` fits its `Schedule` interface.
- **Holidays out of the box.** dial has none and does not guess; see [below](#count-business-days).
- **Lunar and other calendars, or formatting dates for a locale.** Everything here is the Gregorian calendar.
- **Reading whole `.ics` files.** dial reads the four recurrence properties, not events. Use an iCalendar library and pass it those lines.

For recurrence rules alone, [rrule-go](https://github.com/teambition/rrule-go) is an established port of python-dateutil. dial differs in that it rejects the combinations that the RFC forbids, defines what happens at clock changes, and gives up on a rule that can never match after 400 years of it rather than in the year 9999. For counting business days with ready-made national holidays, [rickar/cal](https://github.com/rickar/cal) ships definitions for many countries, which you then rely on being current. For dates alone, [cloud.google.com/go/civil](https://pkg.go.dev/cloud.google.com/go/civil) is a good small type.

## Install

```sh
go get github.com/luminyra/dial@main
```

There is no released version yet, so this installs the current state of the main branch. dial requires Go 1.27 or later and imports only the standard library.

dial embeds no time zone database. `time.LoadLocation` finds the one of the system or of the Go installation; in a minimal container, import `time/tzdata` in your main package.

## Getting started

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/luminyra/dial"
)

func main() {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		log.Fatal(err)
	}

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
}
```

```text
period 0: 2027-01-31 to 2027-02-28
period 1: 2027-02-28 to 2027-03-31
period 2: 2027-03-31 to 2027-04-30
payday: 2027-02-26 10:00:00 +0800 CST
quiet until: 2027-02-01 07:00:00 +0800 CST
```

<a href="https://images.luminyra.dev/luminyra/github/dial/demo.webp"><img src="https://images.luminyra.dev/luminyra/github/dial/demo.webp" alt="A monthly subscription starting January 31, 2027 in Shanghai renews on February 28, March 31 and April 30." width="960"></a>

## Common tasks

### Work with dates

```go
due, err := dial.ParseDate("2027-01-31") // strict: "2027-02-29" is an error
due.AddDays(30)                          // 2027-03-02
due.AddMonths(1)                         // 2027-02-28, the last day of a shorter month
due.Sub(dial.MustDate("2026-12-24"))     // 38
due.In(newYork)                          // 2027-01-31 00:00:00 -0500 EST
dial.DateOf(time.Now().In(newYork))      // today in New York
```

Dates compare with `==`, can be map keys, and encode as `"2027-01-31"` in JSON. They store as text and scan from `DATE` columns; use `sql.Null[dial.Date]` for nullable ones. `NewDate` and `ParseDate` accept the years 1 to 9999. Arithmetic is not checked, but a result outside those years fails to encode.

`due.In(loc)` is the first instant of the day, which is not always midnight: in São Paulo, November 4 of 2018 began at 01:00.

### Bill a subscription

```go
cycle, err := dial.NewCycle(anchor, 1, dial.Yearly) // from February 29, 2024, 15:30
p := cycle.PeriodAt(now)                            // the period that contains now
p.Index                                             // 3
p.Start, p.End                                      // 2027-02-28 15:30 and 2028-02-29 15:30
```

Units are `Daily`, `Weekly`, `Monthly` and `Yearly`, with any interval: 3 and `Monthly` bill each quarter. Periods are half-open. They include `Start` and exclude `End`, the `Start` of the next one, so each instant is in exactly one period, also before the anchor, where indexes are negative. `Period(n)` and `PeriodAt` take constant time.

The location of the anchor decides the dates and the time of day. Store the anchor and the zone, and never replace the anchor with the latest boundary: that is how a subscription loses its 31st.

### Repeat an event

```go
set, err := dial.ParseSet(`DTSTART;TZID=America/New_York:20270301T090000
RRULE:FREQ=WEEKLY;BYDAY=MO
EXDATE;TZID=America/New_York:20270308T090000
RDATE;TZID=America/New_York:20270309T140000`, nil)
if err != nil {
	return err
}
series, err := set.Series()
if err != nil {
	return err
}
for t := range series.Between(from, to) { // March 1 09:00, March 9 14:00, March 15 09:00
	...
}
```

A rule alone needs only a start: `rule.Series(start)`. Build one in code as a `dial.Rule`:

```go
rule := dial.Rule{
	Freq:  dial.Monthly,
	ByDay: []dial.WeekdayNum{dial.Nth(2, time.Tuesday), dial.Nth(-1, time.Friday)},
	Until: dial.UntilDate(dial.MustDate("2027-02-28")),
}
rule.String() // FREQ=MONTHLY;UNTIL=20270228;BYDAY=2TU,-1FR
```

| Call | Returns |
| --- | --- |
| `series.Next(t)` | the first occurrence strictly after `t`, or the zero time |
| `series.Between(from, to)` | those from `from`, inclusive, to `to`, exclusive |
| `series.After(t)` | those strictly after `t` |
| `series.All()` | all of them; stop the loop yourself if the rule is endless |

`Rule` and `Set` encode as text, also in JSON. A `Set` writes its zone as `TZID`, so its start must be in a location loaded by name.

A recurrence rule is not a billing cycle. `FREQ=MONTHLY` from January 31 skips the months without a 31st, as the RFC requires. Use a `Cycle`, or `BYMONTHDAY=-1`, for the end of the month.

Where the RFC leaves a choice or practice varies, dial does this:

- **A start that the rule does not match** is not an occurrence. Add it to `RDates` to have it anyway. Without a rule, the start is one.
- **`UNTIL` as a date** includes that whole day in the zone of the start, also if the start has a time.
- **`BYDAY=SU,1MO`** means every Sunday and the first Monday.
- **`BYWEEKNO` without `BYDAY`** gives all seven days of the week. A day belongs to the year of its date, even if its week belongs to the next.
- **`BYSETPOS` in a weekly rule** counts from the beginning of the first week, also if the start is later in it.
- **Second 60** counts as 59.

Unknown rule parts such as `RSCALE`, and `EXRULE`, `RDATE` periods and any property except `DTSTART`, `RRULE`, `RDATE` and `EXDATE`, give `ErrUnsupported`.

### Accept rules from users

`ParseRule` takes at most 8 KiB, `ParseSet` 64 KiB, and `COUNT` at most 100,000. A rule that never matches, such as February 30, is recognized once the calendar has gone through its cycle of 400 years. The most expensive searches are the first one in a rule with a large `COUNT`, and those of rules that repeat by the hour or faster and match rarely; if you do not need such rules, reject `rule.Freq < dial.Daily`. Limit how many occurrences you take from a series: an endless rule yields until the year 9999.

### Count business days

```go
var days dial.Days
err := json.Unmarshal([]byte(`{
	"holidays": ["2026-10-01", "2026-10-02", "2026-10-05", "2026-10-06", "2026-10-07"],
	"workdays": ["2026-10-10"]
}`), &days)
...
calendar, err := dial.NewCalendar(days)
trade := dial.MustDate("2026-09-30")
calendar.Add(trade, 1)      // 2026-10-08
calendar.Add(trade, 3)      // 2026-10-10, a Saturday that is worked
calendar.Count(first, last) // business days from first to the day before last
```

`Weekend` defaults to Saturday and Sunday and can be any other days. `Workdays` are worked although they are on a weekend, which mainland China uses to make longer holidays. A date in both lists is an error.

`Add(d, n)` never counts `d` itself, so one business day after a Saturday is the Monday. If your convention first moves a trade to a business day, write `calendar.Add(calendar.OnOrAfter(d), n)`.

dial ships no country's holidays. Governments announce them year by year and change them at short notice; they differ between regions, and between exchanges, banks and employers. A list compiled into a library is wrong until every program that uses it is rebuilt. Keep the list where you can change it, in a file or a table, note who maintains it, and watch its last year: later dates count as ordinary weekdays, without an error.

### Respect quiet hours

```go
quiet, err := dial.NewWindow(dial.MustSpan("22:00-07:00"), loc) // ParseSpan for input
if until := quiet.OpenUntil(now); !until.IsZero() {
	deliverAt = until // 07:00 today or tomorrow
}
```

`Open(t)` tells whether the window is open, `OpenUntil(t)` when it closes, and `NextOpen(t)` when it opens, which is `t` itself if it is open. A window that ends at 07:00 is closed at 07:00. `Clock` and `Span` encode as `"22:00"` and `"22:00-07:00"`.

### Measure working time

```go
support, err := dial.NewHours(dial.Schedule{
	Week:     dial.MondayToFriday(dial.MustSpan("09:00-12:00"), dial.MustSpan("13:00-18:00")),
	Location: berlin,
	Calendar: calendar, // December 25 is a holiday
})
opened := time.Date(2026, 12, 24, 16, 30, 0, 0, berlin) // a Thursday
due, err := support.Add(opened, 4*time.Hour)             // Monday, December 28, 11:30
support.Between(opened, monday10)                        // 2h30m0s
```

`Week` has a list of spans for each day, and a span that crosses midnight belongs to the day on which it starts. Nothing starts on a holiday. The calendar's weekend is not used, since `Week` already says which days are worked. Its extra working days have the hours of `ExtraDay`, or else those of their day of the week; `NewHours` fails if that leaves one without hours.

Work that ends exactly at closing time is due then, not at the next opening.

## How it works

**Clock changes.** Two rules apply everywhere. A single wall time, such as an occurrence, the boundary of a period or the beginning of a day, becomes the first instant at which clocks show that time or a later one. A span of wall time, in a `Window` or in `Hours`, contains the instants at which clocks show a time within it.

| In New York in 2026 | March 8, 02:00 to 03:00 is skipped | November 1, 01:00 to 02:00 is repeated |
| --- | --- | --- |
| An occurrence or boundary at 02:30, or 01:30 | is at 03:00, the change | is in the first pass |
| A window that ends at 02:30, or 01:30 | closes at 03:00 | closes in the first pass, and is open again for the first half of the second |
| Working hours from 00:00 to 06:00 | are five hours | are seven hours |

The first rule is the one that tick applies to cron expressions. RFC 5545 would instead move a skipped 02:30 to 03:30. Several occurrences within one gap are one. A rule that repeats hourly or faster also counts in local time and pauses during the second pass; give it a start in UTC to count elapsed time. If a period or a series starts in the second pass, that start is kept.

**Recurrence.** Every day of an interval is checked against the restrictions as bit sets. Occurrences are the product of the matching days and the times of day, so the nth one that `BYSETPOS` asks for is computed, not listed. Without a `COUNT`, a search starts at the interval of its argument. With one, the first search enumerates the rule to find its last occurrence, which the `Series` keeps. The Gregorian calendar repeats after 400 years, so a rule that has found nothing for that cycle never will. Rules that repeat hourly or faster skip days, hours and minutes that do not match, and end after 400 years without an occurrence.

**Business days.** Whole weeks are multiplied and the listed exceptions are counted by binary search, so `Add` and `Count` do not step through the days. `Hours` goes through the days between its two instants, one at a time.

Years are limited to 1 to 9999. Beyond them a `Period` is zero, a `Series` ends, and `Hours.Add` returns an error.

## API at a glance

| Task | API |
| --- | --- |
| Dates | `Date`, `NewDate`, `ParseDate`, `MustDate`, `DateOf`, `Date.AddDays`, `Date.AddMonths`, `Date.AddYears`, `Date.Sub`, `Date.In`, `Date.At` |
| Billing periods | `Cycle`, `NewCycle`, `Cycle.Period`, `Cycle.PeriodAt`, `Cycle.Periods`, `Period` |
| Recurrence rules | `Rule`, `ParseRule`, `Freq`, `OnDays`, `Nth`, `WeekdayNum`, `Until`, `UntilTime`, `UntilDate`, `Rule.Series` |
| Recurrence sets | `Set`, `ParseSet`, `Set.Series` |
| Occurrences | `Series`, `Series.Next`, `Series.Between`, `Series.After`, `Series.All` |
| Business days | `Days`, `Calendar`, `NewCalendar`, `Calendar.IsBusinessDay`, `Calendar.Add`, `Calendar.Next`, `Calendar.Prev`, `Calendar.OnOrAfter`, `Calendar.OnOrBefore`, `Calendar.Count` |
| Daily windows | `Clock`, `ParseClock`, `Span`, `ParseSpan`, `MustSpan`, `Window`, `NewWindow`, `Window.Open`, `Window.OpenUntil`, `Window.NextOpen` |
| Working hours | `Schedule`, `Week`, `MondayToFriday`, `Hours`, `NewHours`, `Hours.Open`, `Hours.NextOpen`, `Hours.Between`, `Hours.Add` |
| Limits | `MaxRuleText`, `MaxSetText`, `MaxCount`, `MaxInterval` |
| Errors | `ErrDate`, `ErrCycle`, `ErrRule`, `ErrSet`, `ErrUnsupported`, `ErrCalendar`, `ErrHours` |

`Cycle`, `Series`, `Calendar`, `Window` and `Hours` are immutable and safe for concurrent use. `Rule`, `Set`, `Days` and `Schedule` are plain data and are copied when used.

## Development

`make check` checks formatting and module metadata, vets, runs shuffled race tests, enforces 95% statement coverage and fuzzes the parsers. To fuzz for longer, run `make fuzz FUZZTIME=1m`; `make bench` runs the benchmarks. The module and its tests depend only on the Go standard library.

Recurrence rules are tested with every example of RFC 5545 section 3.8.5.3, and with the occurrences of about 1,500 random rules recorded from python-dateutil 4.0.0 in [testdata/dateutil.tsv](testdata/dateutil.tsv). Week numbers are compared with `time.Time.ISOWeek` for 400 years. Clock changes, business days, windows and working hours are compared with brute force, which steps through the minutes or days around clock changes in eleven zones, among them the day that Samoa skipped and the one that Kwajalein repeated.

## Versioning

dial follows [semantic versioning](https://semver.org/). No version has been released yet. Minor releases before v1.0 may change the API. Changes are listed in the [changelog](CHANGELOG.md).

## Contributing

Questions, bug reports and pull requests are welcome. See the [contributing guide](https://github.com/luminyra/.github/blob/main/CONTRIBUTING.md) and [security policy](https://github.com/luminyra/.github/blob/main/SECURITY.md).

dial is released under the [MIT License](LICENSE).
