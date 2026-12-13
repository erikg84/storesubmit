# Changelog

> Reconstructed from git history on 2026-12-13.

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