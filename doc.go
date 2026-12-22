// Package dial does calendar arithmetic for business rules: dates without a
// time, billing periods, recurrence rules, business days, daily windows and
// working hours. It is named after the sundial and has nothing to do with
// dialing a network connection.
//
// # Dates
//
// A [Date] is a day without a time of day or a time zone. It converts to an
// instant only through a location, by [Date.In] or [Date.At].
//
// # Billing periods
//
// A [Cycle] divides time into periods from an anchor. Each boundary is computed
// from the anchor, so a subscription that starts on January 31 renews on the
// last day of February and then on March 31.
//
// # Recurrence
//
// A [Rule] is an RRULE of RFC 5545 and a [Set] adds the start and single dates.
// Their [Series] computes the occurrences one after the other. Rules may come
// from users: sizes are limited, and every enumeration ends.
//
// # Business days and hours
//
// A [Calendar] counts business days with the holidays and extra working days
// that the caller supplies. A [Window] is a daily span of local time that may
// cross midnight, and [Hours] measures working time by a weekly schedule.
//
// # Clock changes
//
// Two rules cover daylight saving time throughout the package. A single wall
// time, such as the boundary of a period or an occurrence, becomes the first
// instant at which clocks show that time or a later one: the moment of the
// change if the time is skipped, and the first pass if it is repeated. A span of
// wall time, as in a Window or in Hours, contains the instants at which clocks
// show a time within it, so a repeated hour counts twice and a skipped one not
// at all.
//
// All intervals are half-open: they include their start and exclude their end.
//
// Locations come from [time.LoadLocation]. This package embeds no time zone
// database and no holidays. All types except the plain data that callers fill
// in are immutable and safe for concurrent use.
package dial
