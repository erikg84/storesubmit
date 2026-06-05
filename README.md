# storesubmit

App store submission CLI — upload AAB/IPA, promote tracks, staged rollout.

Wraps `appctl` and `adb` with a structured, scriptable JSON interface.

## Install

```sh
make install          # builds and copies to ~/.local/bin/storesubmit
```

## Commands

| Command      | Description                                   |
|--------------|-----------------------------------------------|
| `upload`     | Upload .aab or .ipa to Google Play / App Store |
| `promote`    | Promote a release from one track to another   |
| `rollout`    | Set or halt a staged rollout percentage        |
| `status`     | Query current release status                  |
| `diag`       | Check required tools and credentials          |
| `cheatsheet` | Print quick-reference                         |

## Quick start

```sh
# Upload AAB to internal track (Google Play)
storesubmit upload --app com.example.app --path app-release.aab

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

## Required environment variables

| Variable                         | Purpose                                  |
|----------------------------------|------------------------------------------|
| `GOOGLE_APPLICATION_CREDENTIALS` | Path to service-account JSON (Google Play) |
| `APPSTORE_CONNECT_API_KEY`       | Key ID (App Store Connect)               |
| `APPSTORE_CONNECT_ISSUER_ID`     | Issuer UUID (App Store Connect)          |
| `APPSTORE_CONNECT_KEY_FILE`      | Path to .p8 private key                  |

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
    └── core.go           # business logic, pure functions
```
