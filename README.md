# storesubmit

App store release CLI — upload AAB/IPA, wait for processing, submit for review, promote tracks, staged rollout.

Wraps `appctl` and `adb` with a structured, scriptable JSON interface. Every command that changes a store is real unless `--dry-run` is given (storesubmit passes `--yes` to appctl); `--dry-run` only validates and shows the plan.

## Install

```sh
make install          # builds and copies to ~/.local/bin/storesubmit
```

## Commands

| Command      | Description                                   |
|--------------|-----------------------------------------------|
| `upload`     | Upload .aab (Google Play) or .ipa (App Store Connect, via `xcrun altool`) |
| `wait`       | Wait until an uploaded iOS build finishes processing (VALID) |
| `submit`     | Submit a processed iOS build to App Store review |
| `promote`    | Promote a Google Play release from one track to another |
| `rollout`    | Set or halt a Google Play staged rollout percentage |
| `status`     | Query current release status                  |
| `diag`       | Check required tools and credentials          |
| `cheatsheet` | Print quick-reference                         |

## Quick start

```sh
# Upload AAB to internal track (Google Play), with release notes
storesubmit upload --app com.example.app --path app-release.aab --notes-file notes.txt

# iOS: deliver the IPA, wait for processing, then submit for review
storesubmit upload --app venus --path App.ipa --store apple
storesubmit wait   --app venus --version 2.4.0 --build 17
storesubmit submit --app venus --version 2.4.0 --build 17 --whats-new-file notes.txt --dry-run   # plan
storesubmit submit --app venus --version 2.4.0 --build 17 --whats-new-file notes.txt --phased-release

# Promote internal → alpha
storesubmit promote --app com.example.app --from internal --to alpha

# Stage rollout at 10%
storesubmit rollout --app com.example.app --percentage 10

# Check status
storesubmit status --app com.example.app

# Verify tools and env
storesubmit diag
```

## JSON output

Add `--json` to any command:

```json
{
  "schema_version": "1",
  "verdict": "pass",
  "result": { ... }
}
```

On failure:

```json
{
  "schema_version": "1",
  "verdict": "fail",
  "error": {
    "code":       "file_not_found",
    "message":    "file not found: app.aab",
    "suggestion": "verify the file exists"
  }
}
```

## Exit codes

| Code | Meaning              |
|------|----------------------|
| 0    | Success              |
| 1    | Failure              |
| 2    | Usage / bad flags    |
| 3    | File/resource not found |

## Environment variables

These are the variables `appctl` reads (it has built-in defaults when unset).
`storesubmit diag` reports which are set and whether the `*_FILE` paths exist;
it never prints values.

| Variable        | Purpose                                         |
|-----------------|-------------------------------------------------|
| `ASC_KEY_FILE`  | Path to the App Store Connect .p8 private key   |
| `ASC_KEY_ID`    | App Store Connect API key ID                    |
| `ASC_ISSUER_ID` | App Store Connect issuer UUID                   |
| `PLAY_KEY_FILE` | Path to the Google Play service-account JSON    |

Apple uploads also need Xcode (`xcrun altool`); `diag` lists `xcrun` as optional.

## Module structure

```
storesubmit/
├── go.work
├── Makefile
├── cmd/storesubmit/      # github.com/dallaslabs/storesubmit/cmd
│   ├── go.mod
│   └── main.go           # Cobra root + all commands
└── pkg/storesubmit/      # github.com/dallaslabs/storesubmit/pkg
    ├── go.mod
    ├── core.go           # upload, promote, rollout, status, diag
    ├── release.go        # submit, wait
    └── *_test.go         # tests with a fake appctl
```
