# Changelog

All notable changes to this project are documented in this file. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-23

Released as `v0.1.0`.

### Added

- `Date`, a day without a time or a zone, with checked parsing, arithmetic, and text, JSON and SQL encoding.
- `Cycle` and `Period`, billing periods computed from an anchor, so that an anchor on the 31st returns to the 31st after a shorter month.
- `Rule`, `Set` and `Series`, the complete recurrence rules of RFC 5545 with `RDATE` and `EXDATE`, evaluated lazily and with bounded work.
- `Calendar`, business days with holidays and extra working days supplied by the caller.
- `Window`, a daily span of local time that may cross midnight, and `Hours`, working time by a weekly schedule.
