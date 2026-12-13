# Changelog

> Reconstructed from git history on 2026-12-13.

## Unreleased

### Added

- `history` and `diagnose` (alias `doctor`) pass-through commands: appctl's envelope and exit code are returned unchanged.
- `diag --app A` also runs `appctl diagnose A` and embeds its envelope (`result.appctl_diagnose`).
- Failures that come from appctl keep its rich error (`error.appctl_error`, `error.appctl_code`, `error.exit_code`; `suggestion` is appctl's hint) and the process exits with appctl's code (2..7). Exit codes documented in the README.

- `submit` (App Store review: What's New, build attach, export compliance, phased release, review submission) and `wait` (poll until the uploaded build is VALID), wrapping the new `appctl submit` / `appctl builds wait`.
- `upload` now works end to end through `appctl upload`: Google Play `--status`, `--notes`, `--notes-file`, `--notes-lang`; Apple `--validate-only`. Results carry appctl's `mode`, summary and `details`.
- `diag` lists `xcrun` as an optional tool and reports `env_ok` plus a per-file `file_ok`.

### Changed

- appctl verdict `warn` with exit 0 is treated as success (it used to be reported as a failure).
- Real runs pass `--yes` to appctl (its store-changing commands are dry unless `--yes`); `--dry-run` passes `--dry-run`. `promote` and `rollout` call appctl with JSON output.
- `diag` checks the variables appctl really reads (`ASC_KEY_FILE`, `ASC_KEY_ID`, `ASC_ISSUER_ID`, `PLAY_KEY_FILE`) instead of the stale `GOOGLE_APPLICATION_CREDENTIALS` / `APPSTORE_CONNECT_*`; values are never printed.
- `rollout` rejects a percentage of 0 (valid range is above 0 up to 100; `--halt` stops a rollout). `promote` and `rollout` refuse `--store apple`.

## 2026-12-13

### Fixed

- `status` now uses supported appctl commands (`appctl tracks` for Google Play, `appctl versions` for App Store, with `--output json`) instead of a non-existent `appctl status` subcommand, and resolves aliases, Play packages, ASC app IDs, and iOS bundle ids to appctl aliases via `appctl apps`. Status stays read-only; unit tests added with a fake `appctl`.

## 2026-06-05

### Initial release

- cobra CLI with `--json` root flag and JSON envelope output (`schema_version` 1, pass/fail verdict, error code/message/suggestion).
- `upload` — upload an .aab/.ipa to Google Play or the App Store via `appctl`.
- `promote` — move a build between release tracks (e.g. internal → alpha) via `appctl`.
- `rollout` — set or halt a staged rollout percentage via `appctl`.
- `status` — query current release status, with defensive parsing of appctl raw/JSON-lines output.
- `diag` — verify `adb` and `appctl` are available and credentials env vars are set.
- `cheatsheet` — quick-reference card.
- Exit-code convention: 0 success, 1 failure, 2 usage, 3 not found, mapped centrally in `emit()`.
- Makefile targets `build` (bin/storesubmit), `install` (~/.local/bin), `test`, `vet`, `tidy`, `clean`, `help` over a two-module `go.work` (`cmd/storesubmit`, `pkg/storesubmit`).