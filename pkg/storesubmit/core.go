// Package storesubmit provides core business logic for app store submission operations.
// It wraps adb and appctl CLI tools and returns structured results.
package storesubmit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ─── Envelope ────────────────────────────────────────────────────────────────

// Envelope is the top-level JSON output for every command.
type Envelope struct {
	SchemaVersion string          `json:"schema_version"`
	Verdict       string          `json:"verdict"` // "pass" | "fail"
	Result        json.RawMessage `json:"result,omitempty"`
	Error         *ErrorDetail    `json:"error,omitempty"`
}

// ErrorDetail carries structured error information.
type ErrorDetail struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
	// AppctlCode, ExitCode and Appctl are set when the failure came from
	// appctl: Appctl is appctl's complete error object (code, hint,
	// next_actions, upstream, retryable...), passed through unchanged.
	AppctlCode string          `json:"appctl_code,omitempty"`
	ExitCode   int             `json:"exit_code,omitempty"`
	Appctl     json.RawMessage `json:"appctl_error,omitempty"`
}

// NewPass builds a passing envelope around any result value.
func NewPass(result any) Envelope {
	raw, _ := json.Marshal(result)
	return Envelope{SchemaVersion: "1", Verdict: "pass", Result: raw}
}

// NewFail builds a failing envelope.
func NewFail(code, message, suggestion string) Envelope {
	return Envelope{
		SchemaVersion: "1",
		Verdict:       "fail",
		Error:         &ErrorDetail{Code: code, Message: message, Suggestion: suggestion},
	}
}

// ─── Tool helpers ────────────────────────────────────────────────────────────

// ToolCheck reports whether a named binary is available on PATH.
type ToolCheck struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	// Optional tools are reported but never make diag fail.
	Optional bool `json:"optional,omitempty"`
}

// CheckTool probes a single binary.
func CheckTool(name string) ToolCheck {
	p, err := exec.LookPath(name)
	if err != nil {
		return ToolCheck{Name: name, Available: false}
	}
	tc := ToolCheck{Name: name, Available: true, Path: p}
	// Try --version for a quick version string.
	out, err := exec.Command(name, "version").CombinedOutput()
	if err != nil {
		out, _ = exec.Command(name, "--version").CombinedOutput()
	}
	line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	if len(line) > 80 {
		line = line[:80]
	}
	tc.Version = line
	return tc
}

// runCommand executes a command, captures stdout/stderr, and returns them.
func runCommand(name string, args ...string) (stdout, stderr string, err error) {
	var outBuf, errBuf bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return strings.TrimSpace(outBuf.String()), strings.TrimSpace(errBuf.String()), err
}

// ─── appctl helpers ──────────────────────────────────────────────────────────

// appctlOutcome is the {mode, summary, details} result appctl's release
// commands (upload, promote, rollout, submit) return in their JSON envelope.
type appctlOutcome struct {
	Mode    string          `json:"mode"`
	Summary string          `json:"summary"`
	Details json.RawMessage `json:"details"`
}

// runRelease runs `appctl <args> --output json` and decodes the envelope.
// combined is the raw stdout+stderr, used as the failure suggestion.
func runRelease(args ...string) (out appctlOutcome, combined string, err error) {
	full := append(append([]string{}, args...), "--output", "json")
	stdout, stderr, runErr := runCommand("appctl", full...)
	combined = strings.TrimSpace(stdout + "\n" + stderr)
	if ae := parseAppctlFailure(stdout, runErr); ae != nil {
		return out, combined, ae
	}
	if runErr != nil {
		return out, combined, fmt.Errorf("appctl %s failed: %v", args[0], runErr)
	}
	var env struct {
		Verdict string          `json:"verdict"`
		Result  json.RawMessage `json:"result"`
		Error   *ErrorDetail    `json:"error"`
	}
	if jsonErr := json.Unmarshal([]byte(stdout), &env); jsonErr != nil {
		// Older appctl builds print plain text; keep it as the summary.
		out.Summary = strings.TrimSpace(stdout)
		return out, combined, nil
	}
	if env.Verdict != "pass" && env.Verdict != "warn" { // warn = success with warnings
		msg := fmt.Sprintf("appctl %s returned verdict %q", args[0], env.Verdict)
		if env.Error != nil && env.Error.Message != "" {
			msg = env.Error.Message
		}
		return out, combined, fmt.Errorf("%s", msg)
	}
	_ = json.Unmarshal(env.Result, &out)
	return out, combined, nil
}

// lookupAlias maps an alias, Play package, ASC id or bundle id to the appctl
// alias. found is false when appctl does not know the app (the input is returned).
func lookupAlias(app, store string) (alias string, found bool, err error) {
	return findStatusApp(app, store)
}

func normalizeStore(store string) string {
	switch strings.ToLower(strings.TrimSpace(store)) {
	case "android", "play":
		return "google"
	case "ios", "app-store":
		return "apple"
	}
	return strings.ToLower(strings.TrimSpace(store))
}

// ─── Upload ──────────────────────────────────────────────────────────────────

// UploadParams holds parameters for the upload command.
type UploadParams struct {
	Path      string // path to .aab or .ipa file
	App       string // alias, Play package or bundle ID
	Track     string // "internal" | "alpha" | "beta" | "production" (Google only)
	Store     string // "google" | "apple" (inferred from file extension if empty)
	Status    string // Google release status: draft | completed (appctl default per track)
	Notes     string // Google release notes text
	NotesFile string // Google release notes file
	NotesLang string // Google release notes language (default en-US)
	// ValidateOnly asks Apple to validate the IPA instead of delivering it.
	ValidateOnly bool
	// DryRun checks locally and sends nothing that changes a store. When false
	// the upload is real: storesubmit passes --yes to appctl.
	DryRun bool
}

// UploadResult is the structured result for an upload.
type UploadResult struct {
	App        string          `json:"app"`
	File       string          `json:"file"`
	Store      string          `json:"store"`
	Track      string          `json:"track"`
	Mode       string          `json:"mode,omitempty"`
	UploadedAt string          `json:"uploaded_at"`
	DryRun     bool            `json:"dry_run"`
	Output     string          `json:"output,omitempty"`
	Details    json.RawMessage `json:"details,omitempty"`
}

// Upload uploads an AAB or IPA to the appropriate app store via appctl.
func Upload(p UploadParams) Envelope {
	if p.Path == "" {
		return NewFail("missing_path", "no file path provided", "pass --path /path/to/app.aab or --path /path/to/app.ipa")
	}
	abs, err := filepath.Abs(p.Path)
	if err != nil {
		return NewFail("bad_path", fmt.Sprintf("cannot resolve path: %v", err), "check the file path")
	}
	if _, err := os.Stat(abs); err != nil {
		return NewFail("file_not_found", fmt.Sprintf("file not found: %s", abs), "verify the file exists")
	}

	ext := strings.ToLower(filepath.Ext(abs))
	store := normalizeStore(p.Store)
	if store == "" {
		switch ext {
		case ".aab":
			store = "google"
		case ".ipa":
			store = "apple"
		default:
			return NewFail("unknown_format", fmt.Sprintf("unrecognised file extension: %s", ext),
				"provide a .aab or .ipa file (appctl does not upload .apk)")
		}
	}
	if store != "google" && store != "apple" {
		return NewFail("invalid_store", fmt.Sprintf("unsupported store %q", p.Store), "use google or apple")
	}

	track := p.Track
	if track == "" {
		track = "internal"
	}
	if p.App == "" {
		return NewFail("missing_app", "no app identifier provided", "pass --app <alias, package, or bundle id>")
	}

	args := []string{"upload", "--file", abs, "--store", store}
	if store == "google" {
		args = append(args, "--app", p.App, "--track", track)
		if p.Status != "" {
			args = append(args, "--status", p.Status)
		}
		if p.Notes != "" {
			args = append(args, "--notes", p.Notes)
		}
		if p.NotesFile != "" {
			args = append(args, "--notes-file", p.NotesFile)
		}
		if p.NotesLang != "" {
			args = append(args, "--notes-lang", p.NotesLang)
		}
	} else {
		alias, found, err := lookupAlias(p.App, "apple")
		if err != nil {
			return NewFail("upload_failed", err.Error(), "check appctl apps --output json")
		}
		if found {
			args = append(args, "--app", alias)
		}
		if p.ValidateOnly {
			args = append(args, "--validate-only")
		}
	}
	if p.DryRun {
		args = append(args, "--dry-run")
	} else {
		args = append(args, "--yes")
	}

	out, combined, err := runRelease(args...)
	if err != nil {
		return FailFrom("upload_failed", err, combined)
	}
	return NewPass(UploadResult{
		App:        p.App,
		File:       abs,
		Store:      store,
		Track:      track,
		Mode:       out.Mode,
		UploadedAt: time.Now().UTC().Format(time.RFC3339),
		DryRun:     p.DryRun,
		Output:     firstNonEmpty(out.Summary, combined),
		Details:    out.Details,
	})
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ─── Promote ─────────────────────────────────────────────────────────────────

// PromoteParams holds parameters for the promote command.
type PromoteParams struct {
	App       string
	FromTrack string
	ToTrack   string
	Store     string
	Status    string // draft | completed (appctl default per destination track)
	DryRun    bool   // validate only; otherwise --yes is passed and the promotion commits
}

// PromoteResult is the structured result for a promote operation.
type PromoteResult struct {
	App       string          `json:"app"`
	Store     string          `json:"store"`
	FromTrack string          `json:"from_track"`
	ToTrack   string          `json:"to_track"`
	Mode      string          `json:"mode,omitempty"`
	DryRun    bool            `json:"dry_run"`
	Output    string          `json:"output,omitempty"`
	Details   json.RawMessage `json:"details,omitempty"`
}

// Promote copies the latest release of one Google Play track to another via appctl.
func Promote(p PromoteParams) Envelope {
	if p.App == "" {
		return NewFail("missing_app", "no app identifier provided", "pass --app com.example.myapp")
	}
	if p.FromTrack == "" || p.ToTrack == "" {
		return NewFail("missing_tracks", "both --from and --to tracks are required",
			"example: --from internal --to alpha")
	}

	store := normalizeStore(p.Store)
	if store == "" {
		store = "google"
	}
	if store != "google" {
		return NewFail("invalid_store", fmt.Sprintf("promote only applies to google, got %q", p.Store),
			"App Store releases are sent with: storesubmit submit")
	}

	args := []string{"promote",
		"--app", p.App,
		"--from", p.FromTrack,
		"--to", p.ToTrack,
		"--store", store,
	}
	if p.Status != "" {
		args = append(args, "--status", p.Status)
	}
	if p.DryRun {
		args = append(args, "--dry-run")
	} else {
		args = append(args, "--yes")
	}

	out, combined, err := runRelease(args...)
	if err != nil {
		return FailFrom("promote_failed", err, combined)
	}
	return NewPass(PromoteResult{
		App:       p.App,
		Store:     store,
		FromTrack: p.FromTrack,
		ToTrack:   p.ToTrack,
		Mode:      out.Mode,
		DryRun:    p.DryRun,
		Output:    firstNonEmpty(out.Summary, combined),
		Details:   out.Details,
	})
}

// ─── Rollout ─────────────────────────────────────────────────────────────────

// RolloutParams holds parameters for staged rollout operations.
type RolloutParams struct {
	App        string
	Track      string
	Store      string
	Percentage float64 // (0, 100]; 100 completes the rollout
	Halt       bool    // if true, halt the current rollout
	DryRun     bool    // validate only; otherwise --yes is passed and the change commits
}

// RolloutResult is the structured result for a rollout operation.
type RolloutResult struct {
	App        string          `json:"app"`
	Store      string          `json:"store"`
	Track      string          `json:"track"`
	Percentage float64         `json:"percentage"`
	Halted     bool            `json:"halted"`
	Mode       string          `json:"mode,omitempty"`
	DryRun     bool            `json:"dry_run"`
	Output     string          `json:"output,omitempty"`
	Details    json.RawMessage `json:"details,omitempty"`
}

// Rollout sets or halts a staged rollout percentage via appctl.
func Rollout(p RolloutParams) Envelope {
	if p.App == "" {
		return NewFail("missing_app", "no app identifier provided", "pass --app com.example.myapp")
	}

	track := p.Track
	if track == "" {
		track = "production"
	}
	store := normalizeStore(p.Store)
	if store == "" {
		store = "google"
	}
	if store != "google" {
		return NewFail("invalid_store", fmt.Sprintf("rollout only applies to google, got %q", p.Store),
			"App Store phased release is enabled with: storesubmit submit --phased-release")
	}

	if !p.Halt {
		if p.Percentage <= 0 || p.Percentage > 100 {
			return NewFail("invalid_percentage",
				fmt.Sprintf("percentage %.1f is out of range (0, 100]", p.Percentage),
				"use a value above 0 and up to 100, or --halt")
		}
	}

	var args []string
	if p.Halt {
		args = []string{"rollout", "halt",
			"--app", p.App,
			"--track", track,
			"--store", store,
		}
	} else {
		args = []string{"rollout", "set",
			"--app", p.App,
			"--track", track,
			"--store", store,
			"--percentage", fmt.Sprintf("%.1f", p.Percentage),
		}
	}
	if p.DryRun {
		args = append(args, "--dry-run")
	} else {
		args = append(args, "--yes")
	}

	out, combined, err := runRelease(args...)
	if err != nil {
		return FailFrom("rollout_failed", err, combined)
	}
	return NewPass(RolloutResult{
		App:        p.App,
		Store:      store,
		Track:      track,
		Percentage: p.Percentage,
		Halted:     p.Halt,
		Mode:       out.Mode,
		DryRun:     p.DryRun,
		Output:     firstNonEmpty(out.Summary, combined),
		Details:    out.Details,
	})
}

// ─── Status ──────────────────────────────────────────────────────────────────

// StatusParams holds parameters for the status command.
type StatusParams struct {
	App   string
	Store string
	Track string // empty = all tracks
}

// TrackStatus represents the current state of a single release track.
type TrackStatus struct {
	Track      string  `json:"track"`
	Version    string  `json:"version,omitempty"`
	Status     string  `json:"status,omitempty"`
	Percentage float64 `json:"rollout_percentage,omitempty"`
	Raw        string  `json:"raw,omitempty"`
}

// StatusResult is the structured result for a status query.
type StatusResult struct {
	App    string        `json:"app"`
	Store  string        `json:"store"`
	Tracks []TrackStatus `json:"tracks"`
	Raw    string        `json:"raw,omitempty"`
}

type appctlStatusApp struct {
	Alias       string `json:"alias"`
	ASCID       string `json:"ascId"`
	PlayPackage string `json:"playPackage"`
	IOSBundle   string `json:"iosBundle"`
	BundleID    string `json:"bundleId"`
}

// findStatusApp maps store identifiers to the alias expected by appctl; found
// is false (and app returned unchanged) when appctl's registry does not know it.
func findStatusApp(app, store string) (string, bool, error) {
	stdout, stderr, err := runCommand("appctl", "apps", "--output", "json")
	if err != nil {
		return "", false, fmt.Errorf("appctl apps failed: %w: %s", err, strings.TrimSpace(stderr))
	}
	var response struct {
		Verdict string          `json:"verdict"`
		Result  json.RawMessage `json:"result"`
		Error   *ErrorDetail    `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &response); err != nil {
		return "", false, fmt.Errorf("invalid JSON from appctl apps: %w", err)
	}
	if response.Verdict != "pass" {
		if response.Error != nil && response.Error.Message != "" {
			return "", false, fmt.Errorf("appctl apps failed: %s", response.Error.Message)
		}
		return "", false, fmt.Errorf("appctl apps returned verdict %q", response.Verdict)
	}
	var apps []appctlStatusApp
	if err := json.Unmarshal(response.Result, &apps); err != nil {
		return "", false, fmt.Errorf("invalid app registry from appctl: %w", err)
	}
	for _, configured := range apps {
		if strings.EqualFold(configured.Alias, app) {
			return configured.Alias, true, nil
		}
		if store == "google" && strings.EqualFold(configured.PlayPackage, app) {
			return configured.Alias, true, nil
		}
		if store == "apple" && (strings.EqualFold(configured.ASCID, app) ||
			strings.EqualFold(configured.IOSBundle, app) ||
			strings.EqualFold(configured.BundleID, app)) {
			return configured.Alias, true, nil
		}
	}
	return app, false, nil
}

// resolveStatusApp is findStatusApp without the found flag.
func resolveStatusApp(app, store string) (string, error) {
	alias, _, err := findStatusApp(app, store)
	return alias, err
}

// Status queries Google Play tracks or App Store versions through supported appctl commands.
func Status(p StatusParams) Envelope {
	if p.App == "" {
		return NewFail("missing_app", "no app identifier provided", "pass --app <alias, package, or ASC app ID>")
	}
	store := strings.ToLower(strings.TrimSpace(p.Store))
	if store == "" {
		store = "google"
	}
	if store != "google" && store != "apple" {
		return NewFail("invalid_store", fmt.Sprintf("unsupported store %q", p.Store), "use google or apple")
	}
	app, err := resolveStatusApp(p.App, store)
	if err != nil {
		return NewFail("status_failed", err.Error(), "check appctl apps --output json and its configuration")
	}
	subcommand := "tracks"
	if store == "apple" {
		subcommand = "versions"
	}
	stdout, stderr, err := runCommand("appctl", subcommand, app, "--output", "json")
	combined := strings.TrimSpace(stdout + "\n" + stderr)
	if ae := parseAppctlFailure(stdout, err); ae != nil {
		return FailFrom("status_failed", ae, combined)
	}
	if err != nil {
		return NewFail("status_failed", fmt.Sprintf("appctl %s failed: %v", subcommand, err), combined)
	}
	var response struct {
		Verdict string          `json:"verdict"`
		Result  json.RawMessage `json:"result"`
		Error   *ErrorDetail    `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &response); err != nil {
		return NewFail("invalid_status_response",
			fmt.Sprintf("invalid JSON from appctl %s: %v", subcommand, err), combined)
	}
	if response.Verdict != "pass" && response.Verdict != "warn" {
		message := fmt.Sprintf("appctl %s returned verdict %q", subcommand, response.Verdict)
		if response.Error != nil && response.Error.Message != "" {
			message = response.Error.Message
		}
		return NewFail("status_failed", message, "check the appctl response and configured app access")
	}
	result := StatusResult{App: p.App, Store: store, Tracks: []TrackStatus{}}
	if store == "google" {
		var tracks []struct {
			Name         string            `json:"name"`
			Status       string            `json:"status"`
			VersionName  string            `json:"versionName"`
			VersionCodes []json.RawMessage `json:"versionCodes"`
			UserFraction *float64          `json:"userFraction"`
		}
		if err := json.Unmarshal(response.Result, &tracks); err != nil {
			return NewFail("invalid_status_response", fmt.Sprintf("invalid Google Play tracks: %v", err), combined)
		}
		for _, track := range tracks {
			if p.Track != "" && !strings.EqualFold(track.Name, p.Track) {
				continue
			}
			version := track.VersionName
			if version == "" && len(track.VersionCodes) > 0 {
				codes := make([]string, 0, len(track.VersionCodes))
				for _, code := range track.VersionCodes {
					codes = append(codes, strings.Trim(string(code), "\\\""))
				}
				version = strings.Join(codes, ",")
			}
			entry := TrackStatus{Track: track.Name, Version: version, Status: track.Status}
			if track.UserFraction != nil {
				entry.Percentage = *track.UserFraction * 100
			}
			result.Tracks = append(result.Tracks, entry)
		}
	} else {
		var versions []struct {
			Platform    string `json:"platform"`
			Version     string `json:"versionString"`
			State       string `json:"state"`
			CreatedDate string `json:"createdDate"`
		}
		if err := json.Unmarshal(response.Result, &versions); err != nil {
			return NewFail("invalid_status_response", fmt.Sprintf("invalid App Store versions: %v", err), combined)
		}
		for _, version := range versions {
			if p.Track != "" && !strings.EqualFold(version.Platform, p.Track) {
				continue
			}
			result.Tracks = append(result.Tracks, TrackStatus{
				Track: version.Platform, Version: version.Version, Status: version.State, Raw: version.CreatedDate,
			})
		}
	}
	return NewPass(result)
}

// ─── Diag ────────────────────────────────────────────────────────────────────

// EnvCheck reports whether an environment variable appctl reads is set. The
// value is never reported. For *_FILE variables FileOK says whether the path
// (set, or appctl's default when unset is NOT checked) points to a readable file.
type EnvCheck struct {
	Name    string `json:"name"`
	Present bool   `json:"present"`
	FileOK  *bool  `json:"file_ok,omitempty"`
	Hint    string `json:"hint,omitempty"`
}

// DiagResult is the structured result for the diag command.
type DiagResult struct {
	Tools []ToolCheck `json:"tools"`
	Env   []EnvCheck  `json:"env"`
	// AllOK is true when every required tool is available. Environment
	// variables are reported but do not fail it: appctl has defaults for them.
	AllOK bool `json:"all_ok"`
	// EnvOK is true when every variable below is set (and its file readable).
	EnvOK bool `json:"env_ok"`
	// Appctl is `appctl diagnose` (verdict, exit code and appctl's complete
	// envelope), present when an app was given: it holds the app-level checks.
	Appctl *AppctlDiagnose `json:"appctl_diagnose,omitempty"`
}

// AppctlDiagnose is the outcome of `appctl diagnose` embedded in diag.
type AppctlDiagnose struct {
	Verdict  string          `json:"verdict"`
	ExitCode int             `json:"exit_code"`
	Envelope json.RawMessage `json:"envelope"`
}

// envHints maps the variable names appctl actually reads to a hint.
var envHints = map[string]string{
	"ASC_KEY_FILE":  "path to the App Store Connect .p8 key (uploads, submit, builds wait); appctl default: ~/Downloads/AuthKey_<id>.p8",
	"ASC_KEY_ID":    "App Store Connect API key ID; also passed to xcrun altool for IPA uploads",
	"ASC_ISSUER_ID": "App Store Connect issuer UUID",
	"PLAY_KEY_FILE": "path to the Google Play service-account JSON; appctl default: ~/Downloads/play-service-account.json",
}

// envOrder is the stable order diag reports variables in.
var envOrder = []string{"ASC_KEY_FILE", "ASC_KEY_ID", "ASC_ISSUER_ID", "PLAY_KEY_FILE"}

// Diag checks all required tools and the environment variables appctl uses.
func Diag() DiagResult { return DiagApp("") }

// DiagApp is Diag plus, when app is not empty, `appctl diagnose <app>` for
// the app-level checks (credentials with the stores, registry, store state,
// signing). The tool and environment checks stay storesubmit's own.
func DiagApp(app string) DiagResult {
	xcrun := CheckTool("xcrun")
	xcrun.Optional = true // only Apple uploads need it
	tools := []ToolCheck{
		CheckTool("adb"),
		CheckTool("appctl"),
		xcrun,
	}

	envChecks := make([]EnvCheck, 0, len(envOrder))
	envOK := true
	for _, name := range envOrder {
		val := os.Getenv(name)
		ec := EnvCheck{Name: name, Present: val != "", Hint: envHints[name]}
		if !ec.Present {
			envOK = false
		}
		if strings.HasSuffix(name, "_FILE") && ec.Present {
			info, err := os.Stat(val)
			ok := err == nil && !info.IsDir()
			ec.FileOK = &ok
			if !ok {
				envOK = false
			}
		}
		envChecks = append(envChecks, ec)
	}

	allOK := true
	for _, t := range tools {
		if !t.Available && !t.Optional {
			allOK = false
			break
		}
	}

	res := DiagResult{Tools: tools, Env: envChecks, AllOK: allOK, EnvOK: envOK}
	if app != "" {
		raw, exit, fail := Passthrough("diagnose", app)
		if fail != nil {
			res.AllOK = false
			res.Appctl = &AppctlDiagnose{Verdict: "unavailable", ExitCode: exit}
			return res
		}
		var v struct {
			Verdict string `json:"verdict"`
		}
		_ = json.Unmarshal(raw, &v)
		res.Appctl = &AppctlDiagnose{Verdict: v.Verdict, ExitCode: exit, Envelope: raw}
		if v.Verdict == "fail" {
			res.AllOK = false
		}
	}
	return res
}
