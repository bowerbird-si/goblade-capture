# Changelog

All notable changes are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [0.2.0] - 2026-12-17

### Changed

- **Breaking:** Upgraded minimum `github.com/bowerbird-si/goblade` dependency from `v0.8.0` to `v0.9.0`.
- Updated the package kit pin to `kit-v0.3.29`.

### Migration

- **Upgrading from `v0.1.x`:** Upgrade your application to `github.com/bowerbird-si/goblade v0.9.0` before bumping to `goblade-capture v0.2.0`. Public Go APIs are unchanged. Applications staying on `goblade v0.8.x` can continue on `v0.1.x`, which receives security fixes until 17 Mar 2027.

## [0.1.0] - 2026-12-14

### Added

- Register `@capture` and `@endcapture` with `capture.New` for GoBlade.
- Call stored partials with positional arguments and defaults. Each call returns trusted HTML.
- Replay 96 PHP fixtures with exact expectations for Go-specific outcomes.
