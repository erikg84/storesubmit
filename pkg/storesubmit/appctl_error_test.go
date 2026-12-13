package storesubmit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const richErr = `{"schema_version":"2","verdict":"fail","command":"upload","mode":"applied","error":{"code":"PLAY_WRONG_SIGNING_KEY","category":"precondition","message":"wrong key","hint":"re-sign with the upload key","retryable":false,"next_actions":[{"command":"appctl capabilities --playbook wrong-signing-key","why":"steps"}],"upstream":{"store":"google","fields":{"expected_sha1":"AA"}},"exit_code":5}}`

func installRichAppctl(t *testing.T, diagVerdict string, diagExit int) {
	t.Helper()
	dir := t.TempDir()
	script := strings.Join([]string{
		"#!/bin/sh",
		"case \"$1\" in",
		"  apps) printf '%s\\n' '{\"schema_version\":\"2\",\"verdict\":\"pass\",\"result\":[{\"alias\":\"demo\",\"ascId\":\"1\",\"playPackage\":\"org.example.app\"}]}' ;;",
		"  upload) printf '%s\\n' '" + richErr + "'; exit 5 ;;",
		"  history) printf '%s\\n' '{\"schema_version\":\"2\",\"verdict\":\"warn\",\"command\":\"history\",\"result\":{\"total_events\":2}}'; exit 7 ;;",
		"  diagnose) printf '%s\\n' '{\"schema_version\":\"2\",\"verdict\":\"" + diagVerdict + "\",\"command\":\"diagnose\",\"result\":{\"verdict\":\"" + diagVerdict + "\"},\"error\":null}'; exit " + itoa(diagExit) + " ;;",
		"  *) exit 8 ;;",
		"esac",
	}, "\n")
	if err := os.WriteFile(filepath.Join(dir, "appctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestAppctlRichErrorIsPreserved(t *testing.T) {
	installRichAppctl(t, "pass", 0)
	aab := filepath.Join(t.TempDir(), "a.aab")
	os.WriteFile(aab, []byte("x"), 0o644)
	env := Upload(UploadParams{Path: aab, App: "demo", Store: "google", DryRun: true})
	if env.Verdict != "fail" || env.Error == nil {
		t.Fatalf("%+v", env)
	}
	if env.Error.Code != "upload_failed" || env.Error.AppctlCode != "PLAY_WRONG_SIGNING_KEY" || env.Error.ExitCode != 5 || env.Error.Suggestion != "re-sign with the upload key" {
		t.Fatalf("%+v", env.Error)
	}
	var inner struct {
		NextActions []struct{ Command string } `json:"next_actions"`
		Upstream    struct {
			Fields map[string]string `json:"fields"`
		} `json:"upstream"`
	}
	if err := json.Unmarshal(env.Error.Appctl, &inner); err != nil || len(inner.NextActions) != 1 || inner.Upstream.Fields["expected_sha1"] != "AA" {
		t.Fatalf("appctl error not intact: %s", env.Error.Appctl)
	}
	if ExitCodeFor(env) != 5 {
		t.Fatalf("exit %d", ExitCodeFor(env))
	}
}

func TestExitCodeMapping(t *testing.T) {
	cases := map[string]int{"missing_app": 2, "file_not_found": 3, "upload_failed": 1}
	for code, want := range cases {
		if got := ExitCodeFor(NewFail(code, "m", "")); got != want {
			t.Errorf("%s: %d want %d", code, got, want)
		}
	}
	if ExitCodeFor(NewPass(nil)) != 0 {
		t.Error("pass must be 0")
	}
}

func TestPassthroughKeepsEnvelopeAndExit(t *testing.T) {
	installRichAppctl(t, "pass", 0)
	raw, exit, fail := Passthrough("history", "demo")
	if fail != nil || exit != 7 || !strings.Contains(string(raw), `"total_events":2`) {
		t.Fatalf("%v %d %s", fail, exit, raw)
	}
}

func TestDiagAppEmbedsAppctlDiagnose(t *testing.T) {
	installRichAppctl(t, "fail", 5)
	res := DiagApp("demo")
	if res.Appctl == nil || res.Appctl.Verdict != "fail" || res.Appctl.ExitCode != 5 || res.AllOK {
		t.Fatalf("%+v", res.Appctl)
	}
	if !strings.Contains(string(res.Appctl.Envelope), `"command":"diagnose"`) {
		t.Fatal("envelope not embedded")
	}
	installRichAppctl(t, "pass", 0)
	if r := DiagApp("demo"); r.Appctl == nil || r.Appctl.Verdict != "pass" {
		t.Fatalf("%+v", r.Appctl)
	}
}
