package storesubmit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// AppctlError is a failure reported by appctl in its v2 envelope. It keeps
// the whole error object (code, hint, next_actions, upstream, exit_code...)
// so callers can pass it on intact.
type AppctlError struct {
	Message  string
	Code     string
	Hint     string
	ExitCode int
	Raw      json.RawMessage // the complete appctl `error` object, byte for byte
	Verdict  string
	Warnings json.RawMessage
}

func (e *AppctlError) Error() string { return e.Message }

// parseAppctlFailure decodes appctl's stdout. It returns a non-nil
// AppctlError when the envelope carries an error (any exit code).
func parseAppctlFailure(stdout string, runErr error) *AppctlError {
	var env struct {
		Verdict  string          `json:"verdict"`
		Error    json.RawMessage `json:"error"`
		Warnings json.RawMessage `json:"warnings"`
	}
	if json.Unmarshal([]byte(stdout), &env) != nil || len(env.Error) == 0 || string(env.Error) == "null" {
		return nil
	}
	var e struct {
		Code     string `json:"code"`
		Message  string `json:"message"`
		Hint     string `json:"hint"`
		ExitCode int    `json:"exit_code"`
	}
	if json.Unmarshal(env.Error, &e) != nil {
		return nil
	}
	if e.ExitCode == 0 {
		e.ExitCode = exitCodeOf(runErr)
	}
	return &AppctlError{Message: e.Message, Code: e.Code, Hint: e.Hint, ExitCode: e.ExitCode, Raw: env.Error, Verdict: env.Verdict, Warnings: env.Warnings}
}

func exitCodeOf(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return 0
}

// FailFrom builds a failing envelope for err. When err is an appctl failure
// the envelope keeps appctl's rich error intact under error.appctl_error and
// mirrors its code, hint and exit code; otherwise it behaves like NewFail.
func FailFrom(code string, err error, suggestion string) Envelope {
	var ae *AppctlError
	if errors.As(err, &ae) {
		env := NewFail(code, ae.Message, firstNonEmpty(ae.Hint, suggestion))
		env.Error.AppctlCode = ae.Code
		env.Error.ExitCode = ae.ExitCode
		env.Error.Appctl = ae.Raw
		return env
	}
	return NewFail(code, err.Error(), suggestion)
}

// ExitCodeFor maps a failing envelope to the process exit code. A failure
// that carries appctl's exit code keeps it (2 usage, 3 not found, 4 auth,
// 5 precondition, 6 upstream/retryable, 7 partial); storesubmit's own
// failures use 1 (generic), 2 (usage) and 3 (not found).
func ExitCodeFor(env Envelope) int {
	if env.Verdict == "pass" {
		return 0
	}
	if env.Error != nil && env.Error.ExitCode >= 2 && env.Error.ExitCode <= 7 {
		return env.Error.ExitCode
	}
	if env.Error != nil {
		switch env.Error.Code {
		case "file_not_found", "not_found":
			return 3
		case "missing_app", "missing_path", "missing_tracks", "invalid_percentage", "missing_version", "missing_build", "missing_notes":
			return 2
		}
	}
	return 1
}

// Passthrough runs `appctl <args> --output json` and returns appctl's
// envelope bytes untouched together with appctl's own exit code. The
// returned Envelope is non-nil only when appctl could not be run or did
// not answer with a JSON envelope.
func Passthrough(args ...string) (raw []byte, exit int, fail *Envelope) {
	has := false
	for _, a := range args {
		if a == "-o" || a == "--output" || strings.HasPrefix(a, "--output=") {
			has = true
		}
	}
	full := append([]string{}, args...)
	if !has {
		full = append(full, "--output", "json")
	}
	stdout, stderr, err := runCommand("appctl", full...)
	var probe map[string]any
	if json.Unmarshal([]byte(stdout), &probe) != nil {
		msg := "appctl did not return a JSON envelope"
		if err != nil {
			msg = fmt.Sprintf("appctl %s failed: %v", args[0], err)
		}
		f := NewFail("appctl_failed", msg, strings.TrimSpace(stdout+"\n"+stderr))
		f.Error.ExitCode = exitCodeOf(err)
		return nil, 1, &f
	}
	return []byte(stdout), exitCodeOf(err), nil
}
