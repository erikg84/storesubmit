package storesubmit

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// ─── Submit (App Store review) ───────────────────────────────────────────────

// SubmitParams holds parameters for submitting a processed build for review.
type SubmitParams struct {
	App           string
	Version       string // marketing version, e.g. 2.4.0
	Build         string // build number (CFBundleVersion)
	WhatsNew      string
	WhatsNewFile  string
	SkipWhatsNew  bool
	Locales       []string
	PhasedRelease bool
	ReleaseType   string // MANUAL | AFTER_APPROVAL
	// UsesNonExemptEncryption answers export compliance when the build has no answer.
	UsesNonExemptEncryption bool
	// DryRun only prints appctl's plan (read-only checks). When false the
	// submission is real: --yes is passed to appctl.
	DryRun bool
}

// SubmitResult is the structured result for a submit.
type SubmitResult struct {
	App     string          `json:"app"`
	Version string          `json:"version"`
	Build   string          `json:"build"`
	Mode    string          `json:"mode,omitempty"`
	DryRun  bool            `json:"dry_run"`
	Output  string          `json:"output,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
}

// Submit submits an App Store version for review through `appctl submit`.
func Submit(p SubmitParams) Envelope {
	if p.App == "" {
		return NewFail("missing_app", "no app identifier provided", "pass --app <alias or ASC app id>")
	}
	if p.Version == "" {
		return NewFail("missing_version", "no version provided", "pass --version 2.4.0")
	}
	if p.Build == "" {
		return NewFail("missing_build", "no build number provided", "pass --build 17")
	}
	if p.WhatsNew == "" && p.WhatsNewFile == "" && !p.SkipWhatsNew {
		return NewFail("missing_notes", "no What's New text provided",
			"pass --whats-new-file notes.txt (or --whats-new, or --skip-whats-new for a first release)")
	}
	if p.WhatsNewFile != "" {
		if _, err := os.Stat(p.WhatsNewFile); err != nil {
			return NewFail("file_not_found", fmt.Sprintf("file not found: %s", p.WhatsNewFile), "verify the file exists")
		}
	}
	alias, _, err := lookupAlias(p.App, "apple")
	if err != nil {
		return NewFail("submit_failed", err.Error(), "check appctl apps --output json")
	}

	args := []string{"submit", alias, "--version", p.Version, "--build", p.Build}
	switch {
	case p.SkipWhatsNew:
		args = append(args, "--skip-whats-new")
	case p.WhatsNewFile != "":
		args = append(args, "--whats-new-file", p.WhatsNewFile)
	default:
		args = append(args, "--whats-new", p.WhatsNew)
	}
	for _, locale := range p.Locales {
		args = append(args, "--locale", locale)
	}
	if p.PhasedRelease {
		args = append(args, "--phased-release")
	}
	if p.ReleaseType != "" {
		args = append(args, "--release-type", strings.ToUpper(p.ReleaseType))
	}
	if p.UsesNonExemptEncryption {
		args = append(args, "--uses-non-exempt-encryption")
	}
	if p.DryRun {
		args = append(args, "--dry-run")
	} else {
		args = append(args, "--yes")
	}

	out, combined, err := runRelease(args...)
	if err != nil {
		return FailFrom("submit_failed", err, combined)
	}
	return NewPass(SubmitResult{
		App: alias, Version: p.Version, Build: p.Build, Mode: out.Mode, DryRun: p.DryRun,
		Output: firstNonEmpty(out.Summary, combined), Details: out.Details,
	})
}

// ─── Wait (App Store build processing) ───────────────────────────────────────

// WaitParams holds parameters for waiting on build processing.
type WaitParams struct {
	App      string
	Version  string
	Build    string
	Timeout  time.Duration // 0 = appctl default
	Interval time.Duration // 0 = appctl default
}

// WaitResult is the structured result for a wait.
type WaitResult struct {
	App     string          `json:"app"`
	Version string          `json:"version"`
	Build   string          `json:"build"`
	State   string          `json:"processing_state,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
}

// Wait blocks until App Store Connect finished processing the build.
func Wait(p WaitParams) Envelope {
	if p.App == "" {
		return NewFail("missing_app", "no app identifier provided", "pass --app <alias or ASC app id>")
	}
	if p.Version == "" {
		return NewFail("missing_version", "no version provided", "pass --version 2.4.0")
	}
	if p.Build == "" {
		return NewFail("missing_build", "no build number provided", "pass --build 17")
	}
	alias, _, err := lookupAlias(p.App, "apple")
	if err != nil {
		return NewFail("wait_failed", err.Error(), "check appctl apps --output json")
	}
	args := []string{"builds", "wait", alias, "--version", p.Version, "--build", p.Build}
	if p.Timeout > 0 {
		args = append(args, "--timeout", p.Timeout.String())
	}
	if p.Interval > 0 {
		args = append(args, "--interval", p.Interval.String())
	}
	full := append(append([]string{}, args...), "--output", "json")
	stdout, stderr, runErr := runCommand("appctl", full...)
	combined := strings.TrimSpace(stdout + "\n" + stderr)
	if ae := parseAppctlFailure(stdout, runErr); ae != nil {
		return FailFrom("wait_failed", ae, combined)
	}
	if runErr != nil {
		return NewFail("wait_failed", fmt.Sprintf("appctl builds wait failed: %v", runErr), combined)
	}
	var env struct {
		Verdict string          `json:"verdict"`
		Result  json.RawMessage `json:"result"`
	}
	var parsed struct {
		Build struct {
			ProcessingState string `json:"processingState"`
		} `json:"build"`
	}
	state := ""
	var raw json.RawMessage
	if json.Unmarshal([]byte(stdout), &env) == nil && json.Unmarshal(env.Result, &parsed) == nil {
		state = parsed.Build.ProcessingState
		raw = env.Result
	}
	return NewPass(WaitResult{App: alias, Version: p.Version, Build: p.Build, State: state, Details: raw})
}
