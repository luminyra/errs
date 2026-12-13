# Changelog

All notable changes to this project are documented in this file. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-14

Released as `v0.2.0`.

### Added

- `Key.Outer` returns the outermost value of an attribute, so an outer layer such as an API boundary can override a status or a public message that a lower layer set. `Key.From` still returns the innermost value.
- `Sentinel` creates an error without a time or stack trace, for package-level sentinels compared with `errors.Is`.

### Changed

- `Error.Time`, `Error.Stack`, `%+v` and `LogValue` use the innermost error of the chain that has a stack trace, skipping sentinels. Without one, `Time` is zero, `Stack` is empty, `%+v` prints no stack section, and `LogValue` has no `time` or `stacktrace` entry.
- `Key.From`, `Key.Outer`, `Error.Attrs`, `Error.Time`, `Error.Stack`, `%+v` and `LogValue` see every branch of an `errors.Join` (or of `fmt.Errorf` with several `%w`), not only the first. Errors are ordered in depth-first pre-order, as `errors.Is` visits them; the last in that order is the innermost, so in `errors.Join(a, b)` `Key.From` prefers a value in `b` and `Key.Outer` one in `a`. Previously attributes on later branches were invisible.
- `Wrap`, `Errorf` and `Recover` no longer capture a time and stack trace when their cause already contains an `*Error` with one, since only the innermost trace is ever reported. Wrapping an errs error is about 8 times faster and allocates once instead of twice.

## [0.1.0] - 2026-11-26

### Added

- Structured errors with `slog.Attr` attributes, typed `Key[T]` lookups, stack traces, `%+v` formatting, `slog.LogValuer` support and panic recovery.
- Errors capture their stack into a fixed buffer, cache the formatted trace, and walk chains without allocating: logging an error allocates 4 times instead of 26.
- Benchmarks (`make bench`).
- A Makefile with the development tasks (`make help`).
- Requires Go 1.27 or later.
