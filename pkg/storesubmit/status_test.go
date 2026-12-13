package storesubmit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func installFakeAppctl(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	script := strings.Join([]string{
		"#!/bin/sh",
		"case \"$1\" in",
		"  apps)",
		"    printf '%s\\n' '{\"schema_version\":\"1\",\"verdict\":\"pass\",\"result\":[{\"alias\":\"demo\",\"ascId\":\"1234567890\",\"playPackage\":\"org.example.app\"}]}'",
		"    ;;",
		"  tracks)",
		"    [ \"$2\" = \"demo\" ] || exit 9",
		"    printf '%s\\n' '{\"schema_version\":\"1\",\"verdict\":\"pass\",\"result\":[{\"name\":\"production\",\"status\":\"completed\",\"versionName\":\"1.2\",\"versionCodes\":[42],\"userFraction\":0.25},{\"name\":\"internal\",\"status\":\"draft\",\"versionCodes\":[41]}]}'",
		"    ;;",
		"  versions)",
		"    [ \"$2\" = \"demo\" ] || exit 9",
		"    printf '%s\\n' '{\"schema_version\":\"1\",\"verdict\":\"pass\",\"result\":[{\"platform\":\"iOS\",\"versionString\":\"2.4\",\"state\":\"READY_FOR_SALE\",\"createdDate\":\"2026-12-01T00:00:00Z\"}]}'",
		"    ;;",
		"  *) exit 8 ;;",
		"esac",
	}, "\n")
	path := filepath.Join(dir, "appctl")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func decodeStatusResult(t *testing.T, envelope Envelope) StatusResult {
	t.Helper()
	if envelope.Verdict != "pass" {
		t.Fatalf("expected pass, got %#v", envelope.Error)
	}
	var result StatusResult
	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	return result
}

func TestStatusGoogleResolvesPackageAndFiltersTrack(t *testing.T) {
	installFakeAppctl(t)
	result := decodeStatusResult(t, Status(StatusParams{
		App: "org.example.app", Store: "google", Track: "production",
	}))
	if result.App != "org.example.app" || result.Store != "google" {
		t.Fatalf("unexpected identity: %#v", result)
	}
	if len(result.Tracks) != 1 {
		t.Fatalf("expected one filtered track, got %#v", result.Tracks)
	}
	track := result.Tracks[0]
	if track.Track != "production" || track.Status != "completed" || track.Version != "1.2" || track.Percentage != 25 {
		t.Fatalf("unexpected track mapping: %#v", track)
	}
}

func TestStatusAppleResolvesASCID(t *testing.T) {
	installFakeAppctl(t)
	result := decodeStatusResult(t, Status(StatusParams{
		App: "1234567890", Store: "apple",
	}))
	if len(result.Tracks) != 1 {
		t.Fatalf("expected one version, got %#v", result.Tracks)
	}
	version := result.Tracks[0]
	if version.Track != "iOS" || version.Version != "2.4" || version.Status != "READY_FOR_SALE" {
		t.Fatalf("unexpected version mapping: %#v", version)
	}
}

func TestStatusRejectsUnknownStore(t *testing.T) {
	envelope := Status(StatusParams{App: "demo", Store: "other"})
	if envelope.Verdict != "fail" || envelope.Error == nil || envelope.Error.Code != "invalid_store" {
		t.Fatalf("unexpected result: %#v", envelope)
	}
}
