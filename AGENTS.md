# AGENTS.md — storesubmit

App store release CLI — uploads AAB/IPA, waits for processing, submits for review, promotes tracks, staged rollout. Wraps the `appctl` and `adb` CLI tools with a scriptable JSON interface.

## Workspace layout

Multi-module Go workspace (`go.work`, Go 1.26.3) with a `replace` directive:

```
go.work                 # use ./cmd/storesubmit and ./pkg/storesubmit
cmd/storesubmit/        # module github.com/dallaslabs/storesubmit/cmd — cobra CLI
pkg/storesubmit/        # module github.com/dallaslabs/storesubmit/pkg — business logic, no external deps
```

- `cmd`'s go.mod replaces `github.com/dallaslabs/storesubmit/pkg` with `../../pkg/storesubmit`.
- Only external dependency in the whole workspace: `github.com/spf13/cobra`.

## Commands

Use the Makefile at the repo root, not raw `go` at the root:

```sh
make build    # builds bin/storesubmit (from cmd/storesubmit)
make install  # build + copy to ~/.local/bin/storesubmit
make test     # go test in pkg/storesubmit and cmd/storesubmit
make vet      # go vet on both modules
make tidy     # go mod tidy in both modules
make clean    # remove bin/ and go clean caches
make help     # list targets
```

Note: unlike some sibling `*ctl` repos, the binary lands in `bin/storesubmit`, not the repo root.

## appctl integration

- `history` and `diagnose` (alias `doctor`) are pass-throughs: all arguments go to `appctl`, stdout is appctl's envelope byte for byte, the exit code is appctl's (see README "Exit codes").
- Other commands wrap appctl failures with `FailFrom` (pkg/storesubmit/appctl_error.go): `error.appctl_error` holds appctl's full error object, `error.exit_code` its exit code; `ExitCodeFor` maps an envelope to the process exit code. Never flatten an appctl error to a string.
- `diag --app A` runs `appctl diagnose A` and embeds its envelope in `result.appctl_diagnose`; tool/env checks stay local.
- appctl verdict `warn` with exit 0 is a success.

## cmd vs pkg boundaries

- `cmd/storesubmit/main.go`: cobra commands (`upload`, `wait`, `submit`, `promote`, `rollout`, `status`, `diag`, `cheatsheet`), flag parsing, `emit()` output/exit-code handling.
- `pkg/storesubmit/core.go`: envelope types (`Envelope`, `NewPass`, `NewFail`), all store operations — `Upload`, `Promote`, `Rollout`, `Status`, `Diag` — plus `release.go` (`Submit`, `Wait`), which shell out to `appctl` (and check `adb`) via `runCommand`.
- New logic belongs in pkg; cmd only wires flags and formats.

## Gotchas

- JSON envelope: `--json` root flag; shape `{schema_version, verdict, result|error}` with error `{code, message, suggestion}`.
- Exit codes are decided in `emit()`: 0 pass; 3 for `file_not_found`/`not_found`; 2 for `missing_app`/`missing_path`/`missing_tracks`/`invalid_percentage`/`missing_version`/`missing_build`/`missing_notes`; 1 otherwise. Adding new error codes means updating that mapping.
- All real work is delegated to the `appctl` binary; `appctl` must be on PATH and configured. `diag` checks `adb` and `appctl`.
- Env vars are the ones appctl reads: `ASC_KEY_FILE`, `ASC_KEY_ID`, `ASC_ISSUER_ID` (App Store Connect) and `PLAY_KEY_FILE` (Play). `diag` reports presence only, never values; `xcrun` is an optional tool (Apple uploads).
- appctl's store-changing commands (`upload`, `promote`, `rollout`, `submit`) are dry unless `--yes`. storesubmit maps `--dry-run` to appctl `--dry-run` and everything else to `--yes`; they are called with `--output json` and decoded by `runRelease` ({mode, summary, details}). Tests use a recording fake `appctl` (`release_test.go`).
- `CheckTool` tries `<tool> version` then falls back to `--version`.
- `status` is read-only and never calls `appctl status` (which does not exist): it resolves the app to an appctl alias via `appctl apps --output json` (matching alias, Play package, ASC app ID, or iOS bundle id), then runs `appctl tracks` (Google Play) or `appctl versions` (App Store) with `--output json` and parses the `{verdict, result, error}` wrapper. Unit tests live in `pkg/storesubmit/status_test.go` using a fake `appctl`.