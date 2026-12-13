package storesubmit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// installRecordingAppctl puts a fake appctl on PATH that appends its argv to a
// file and answers like the real release commands. STORESUBMIT_FAIL=1 makes
// every non-apps call fail with "Error: boom".
func installRecordingAppctl(t *testing.T) (argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args.log")
	script := strings.Join([]string{
		"#!/bin/sh",
		"printf '%s\\n' \"$*\" >> \"$STORESUBMIT_ARGS_FILE\"",
		"if [ \"$1\" != apps ] && [ -n \"$STORESUBMIT_FAIL\" ]; then echo 'Error: boom' >&2; exit 1; fi",
		"case \"$1\" in",
		"  apps) printf '%s\\n' '{\"schema_version\":\"1\",\"verdict\":\"pass\",\"result\":[{\"alias\":\"demo\",\"ascId\":\"1234567890\",\"playPackage\":\"org.example.app\"}]}' ;;",
		"  upload|promote|rollout|submit) printf '%s\\n' '{\"schema_version\":\"1\",\"verdict\":\"pass\",\"result\":{\"action\":\"x\",\"mode\":\"committed\",\"summary\":\"did it\",\"details\":{\"k\":1}}}' ;;",
		"  builds) printf '%s\\n' '{\"schema_version\":\"1\",\"verdict\":\"pass\",\"result\":{\"app\":\"demo\",\"build\":{\"processingState\":\"VALID\"}}}' ;;",
		"  *) exit 8 ;;",
		"esac",
	}, "\n")
	if err := os.WriteFile(filepath.Join(dir, "appctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("STORESUBMIT_ARGS_FILE", argsFile)
	return argsFile
}

// releaseCall returns the last recorded appctl call that is not `apps`.
func releaseCall(t *testing.T, argsFile string) string {
	t.Helper()
	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if !strings.HasPrefix(lines[i], "apps ") {
			return lines[i]
		}
	}
	t.Fatal("no release call recorded")
	return ""
}

func mustPass(t *testing.T, env Envelope) json.RawMessage {
	t.Helper()
	if env.Verdict != "pass" {
		t.Fatalf("expected pass, got %#v", env.Error)
	}
	return env.Result
}

func tempFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestUploadGoogleIsRealUnlessDryRun(t *testing.T) {
	args := installRecordingAppctl(t)
	aab := tempFile(t, "app.aab")
	raw := mustPass(t, Upload(UploadParams{Path: aab, App: "org.example.app", Track: "beta", Status: "draft", Notes: "Fixes", NotesLang: "en-GB"}))
	call := releaseCall(t, args)
	for _, want := range []string{"upload --file " + aab, "--store google", "--app org.example.app", "--track beta", "--status draft", "--notes Fixes", "--notes-lang en-GB", "--yes", "--output json"} {
		if !strings.Contains(call, want) {
			t.Errorf("call %q missing %q", call, want)
		}
	}
	if strings.Contains(call, "--dry-run") {
		t.Errorf("real upload must not pass --dry-run: %s", call)
	}
	var result UploadResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Mode != "committed" || result.Output != "did it" || result.DryRun || len(result.Details) == 0 {
		t.Fatalf("result %#v", result)
	}

	mustPass(t, Upload(UploadParams{Path: aab, App: "org.example.app", DryRun: true}))
	call = releaseCall(t, args)
	if !strings.Contains(call, "--dry-run") || strings.Contains(call, "--yes") || !strings.Contains(call, "--track internal") {
		t.Errorf("dry run call %q", call)
	}
}

func TestUploadAppleResolvesAliasAndSkipsUnknownApps(t *testing.T) {
	args := installRecordingAppctl(t)
	ipa := tempFile(t, "App.ipa")
	mustPass(t, Upload(UploadParams{Path: ipa, App: "1234567890", ValidateOnly: true}))
	call := releaseCall(t, args)
	for _, want := range []string{"--store apple", "--app demo", "--validate-only", "--yes"} {
		if !strings.Contains(call, want) {
			t.Errorf("call %q missing %q", call, want)
		}
	}
	if strings.Contains(call, "--track") || strings.Contains(call, "--status") {
		t.Errorf("track/status are Google-only: %s", call)
	}
	mustPass(t, Upload(UploadParams{Path: ipa, App: "com.unknown.bundle"}))
	if call := releaseCall(t, args); strings.Contains(call, "--app") {
		t.Errorf("unknown apple app must not be passed as --app: %s", call)
	}
}

func TestUploadErrors(t *testing.T) {
	args := installRecordingAppctl(t)
	aab := tempFile(t, "app.aab")
	if env := Upload(UploadParams{Path: "/nonexistent/app.aab", App: "a"}); env.Error == nil || env.Error.Code != "file_not_found" {
		t.Errorf("missing file: %#v", env)
	}
	if env := Upload(UploadParams{Path: tempFile(t, "app.apk"), App: "a"}); env.Error == nil || env.Error.Code != "unknown_format" {
		t.Errorf("apk: %#v", env)
	}
	if env := Upload(UploadParams{Path: aab}); env.Error == nil || env.Error.Code != "missing_app" {
		t.Errorf("missing app: %#v", env)
	}
	if env := Upload(UploadParams{Path: aab, App: "a", Store: "huawei"}); env.Error == nil || env.Error.Code != "invalid_store" {
		t.Errorf("bad store: %#v", env)
	}
	t.Setenv("STORESUBMIT_FAIL", "1")
	env := Upload(UploadParams{Path: aab, App: "org.example.app"})
	if env.Error == nil || env.Error.Code != "upload_failed" || !strings.Contains(env.Error.Suggestion, "boom") {
		t.Errorf("appctl failure must surface its message: %#v", env.Error)
	}
	_ = args
}

func TestPromoteArguments(t *testing.T) {
	args := installRecordingAppctl(t)
	mustPass(t, Promote(PromoteParams{App: "org.example.app", FromTrack: "internal", ToTrack: "alpha", Status: "draft"}))
	call := releaseCall(t, args)
	for _, want := range []string{"promote --app org.example.app --from internal --to alpha --store google", "--status draft", "--yes"} {
		if !strings.Contains(call, want) {
			t.Errorf("call %q missing %q", call, want)
		}
	}
	mustPass(t, Promote(PromoteParams{App: "org.example.app", FromTrack: "internal", ToTrack: "alpha", DryRun: true}))
	if call := releaseCall(t, args); !strings.Contains(call, "--dry-run") || strings.Contains(call, "--yes") {
		t.Errorf("dry run call %q", call)
	}
	if env := Promote(PromoteParams{App: "a", FromTrack: "x", ToTrack: "y", Store: "apple"}); env.Error == nil || env.Error.Code != "invalid_store" {
		t.Errorf("apple promote: %#v", env)
	}
	if env := Promote(PromoteParams{App: "a", FromTrack: "x"}); env.Error == nil || env.Error.Code != "missing_tracks" {
		t.Errorf("missing tracks: %#v", env)
	}
}

func TestRolloutArgumentsAndValidation(t *testing.T) {
	args := installRecordingAppctl(t)
	mustPass(t, Rollout(RolloutParams{App: "org.example.app", Percentage: 10}))
	call := releaseCall(t, args)
	for _, want := range []string{"rollout set --app org.example.app --track production --store google --percentage 10.0", "--yes"} {
		if !strings.Contains(call, want) {
			t.Errorf("call %q missing %q", call, want)
		}
	}
	mustPass(t, Rollout(RolloutParams{App: "org.example.app", Halt: true, DryRun: true}))
	if call := releaseCall(t, args); !strings.HasPrefix(call, "rollout halt --app org.example.app --track production --store google") || !strings.Contains(call, "--dry-run") || strings.Contains(call, "--yes") {
		t.Errorf("halt call %q", call)
	}
	for _, bad := range []float64{0, -5, 101} {
		if env := Rollout(RolloutParams{App: "a", Percentage: bad}); env.Error == nil || env.Error.Code != "invalid_percentage" {
			t.Errorf("percentage %v: %#v", bad, env)
		}
	}
	if env := Rollout(RolloutParams{App: "a", Percentage: 5, Store: "apple"}); env.Error == nil || env.Error.Code != "invalid_store" {
		t.Errorf("apple rollout: %#v", env)
	}
}

func TestSubmitArguments(t *testing.T) {
	args := installRecordingAppctl(t)
	notes := tempFile(t, "notes.txt")
	mustPass(t, Submit(SubmitParams{
		App: "1234567890", Version: "2.4.0", Build: "17", WhatsNewFile: notes,
		Locales: []string{"en-US", "es-MX"}, PhasedRelease: true, ReleaseType: "manual", UsesNonExemptEncryption: true,
	}))
	call := releaseCall(t, args)
	for _, want := range []string{"submit demo --version 2.4.0 --build 17", "--whats-new-file " + notes, "--locale en-US --locale es-MX", "--phased-release", "--release-type MANUAL", "--uses-non-exempt-encryption", "--yes"} {
		if !strings.Contains(call, want) {
			t.Errorf("call %q missing %q", call, want)
		}
	}
	mustPass(t, Submit(SubmitParams{App: "demo", Version: "2.4.0", Build: "17", WhatsNew: "Fixes", DryRun: true}))
	if call := releaseCall(t, args); !strings.Contains(call, "--whats-new Fixes") || !strings.Contains(call, "--dry-run") || strings.Contains(call, "--yes") {
		t.Errorf("dry run call %q", call)
	}
	cases := []struct {
		p    SubmitParams
		code string
	}{
		{SubmitParams{Version: "1", Build: "1", WhatsNew: "x"}, "missing_app"},
		{SubmitParams{App: "demo", Build: "1", WhatsNew: "x"}, "missing_version"},
		{SubmitParams{App: "demo", Version: "1", WhatsNew: "x"}, "missing_build"},
		{SubmitParams{App: "demo", Version: "1", Build: "1"}, "missing_notes"},
		{SubmitParams{App: "demo", Version: "1", Build: "1", WhatsNewFile: "/nonexistent/n.txt"}, "file_not_found"},
	}
	for _, tc := range cases {
		if env := Submit(tc.p); env.Error == nil || env.Error.Code != tc.code {
			t.Errorf("want %s, got %#v", tc.code, env)
		}
	}
	t.Setenv("STORESUBMIT_FAIL", "1")
	if env := Submit(SubmitParams{App: "demo", Version: "1", Build: "1", WhatsNew: "x"}); env.Error == nil || env.Error.Code != "submit_failed" {
		t.Errorf("failure: %#v", env)
	}
}

func TestWaitArgumentsAndResult(t *testing.T) {
	args := installRecordingAppctl(t)
	raw := mustPass(t, Wait(WaitParams{App: "org.example.app", Version: "2.4.0", Build: "17", Timeout: 20 * time.Minute, Interval: 10 * time.Second}))
	call := releaseCall(t, args)
	for _, want := range []string{"builds wait", "--version 2.4.0 --build 17", "--timeout 20m0s", "--interval 10s", "--output json"} {
		if !strings.Contains(call, want) {
			t.Errorf("call %q missing %q", call, want)
		}
	}
	var result WaitResult
	if err := json.Unmarshal(raw, &result); err != nil || result.State != "VALID" {
		t.Fatalf("result %#v err %v", result, err)
	}
	if env := Wait(WaitParams{App: "demo", Version: "1"}); env.Error == nil || env.Error.Code != "missing_build" {
		t.Errorf("missing build: %#v", env)
	}
	t.Setenv("STORESUBMIT_FAIL", "1")
	if env := Wait(WaitParams{App: "demo", Version: "1", Build: "2"}); env.Error == nil || env.Error.Code != "wait_failed" || !strings.Contains(env.Error.Suggestion, "boom") {
		t.Errorf("failure: %#v", env)
	}
}

func TestDiagChecksTheVariablesAppctlReads(t *testing.T) {
	key := tempFile(t, "AuthKey_SECRETID.p8")
	t.Setenv("ASC_KEY_FILE", key)
	t.Setenv("ASC_KEY_ID", "SECRETKEYID")
	t.Setenv("ASC_ISSUER_ID", "")
	t.Setenv("PLAY_KEY_FILE", "/nonexistent/play.json")
	for _, stale := range []string{"GOOGLE_APPLICATION_CREDENTIALS", "APPSTORE_CONNECT_API_KEY", "APPSTORE_CONNECT_ISSUER_ID", "APPSTORE_CONNECT_KEY_FILE"} {
		t.Setenv(stale, "stale-value")
	}
	result := Diag()
	var names []string
	byName := map[string]EnvCheck{}
	for _, e := range result.Env {
		names = append(names, e.Name)
		byName[e.Name] = e
	}
	if strings.Join(names, ",") != "ASC_KEY_FILE,ASC_KEY_ID,ASC_ISSUER_ID,PLAY_KEY_FILE" {
		t.Fatalf("env names %v", names)
	}
	if e := byName["ASC_KEY_FILE"]; !e.Present || e.FileOK == nil || !*e.FileOK {
		t.Errorf("ASC_KEY_FILE %#v", e)
	}
	if e := byName["ASC_ISSUER_ID"]; e.Present {
		t.Errorf("empty var must be absent: %#v", e)
	}
	if e := byName["PLAY_KEY_FILE"]; !e.Present || e.FileOK == nil || *e.FileOK {
		t.Errorf("PLAY_KEY_FILE must flag a missing file: %#v", e)
	}
	if e := byName["ASC_KEY_ID"]; e.FileOK != nil {
		t.Errorf("non-file var has no file check: %#v", e)
	}
	if result.EnvOK {
		t.Error("EnvOK must be false when a variable is unset or its file is missing")
	}
	encoded, _ := json.Marshal(result)
	for _, secret := range []string{"SECRETKEYID", key, "stale-value", "/nonexistent/play.json"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("diag leaked %q", secret)
		}
	}
	for _, tool := range result.Tools {
		if tool.Name == "xcrun" && !tool.Optional {
			t.Error("xcrun must be optional")
		}
	}
}
