// storesubmit — App Store submission CLI
// Uploads AAB/IPA, promotes tracks, manages staged rollouts, and checks status.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/dallaslabs/storesubmit/pkg"
	"github.com/spf13/cobra"
)

// ─── Exit codes ──────────────────────────────────────────────────────────────

const (
	exitOK       = 0
	exitFail     = 1
	exitUsage    = 2
	exitNotFound = 3
)

// ─── Output helpers ──────────────────────────────────────────────────────────

// emit prints the envelope as either structured JSON or human-readable text,
// then exits with the appropriate code.
func emit(env storesubmit.Envelope, asJSON bool) {
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(env)
	} else {
		if env.Verdict == "pass" {
			fmt.Println("OK")
			if env.Result != nil {
				var m map[string]any
				if err := json.Unmarshal(env.Result, &m); err == nil {
					printMap(m, 0)
				}
			}
		} else {
			fmt.Fprintf(os.Stderr, "ERROR [%s]: %s\n", env.Error.Code, env.Error.Message)
			if env.Error.AppctlCode != "" {
				fmt.Fprintf(os.Stderr, "  appctl code: %s (exit %d); full error under --json: error.appctl_error\n", env.Error.AppctlCode, env.Error.ExitCode)
			}
			if env.Error.Suggestion != "" {
				fmt.Fprintf(os.Stderr, "  hint: %s\n", env.Error.Suggestion)
			}
		}
	}

	os.Exit(storesubmit.ExitCodeFor(env))
}

// printMap pretty-prints a flat map with indentation.
func printMap(m map[string]any, indent int) {
	prefix := strings.Repeat("  ", indent)
	for k, v := range m {
		switch val := v.(type) {
		case map[string]any:
			fmt.Printf("%s%s:\n", prefix, k)
			printMap(val, indent+1)
		case []any:
			fmt.Printf("%s%s:\n", prefix, k)
			for _, item := range val {
				if sub, ok := item.(map[string]any); ok {
					printMap(sub, indent+1)
					fmt.Println()
				} else {
					fmt.Printf("%s  - %v\n", prefix, item)
				}
			}
		default:
			if val != nil && fmt.Sprintf("%v", val) != "" {
				fmt.Printf("%s%-24s %v\n", prefix, k+":", val)
			}
		}
	}
}

// usageError prints a usage error and exits 2.
func usageError(cmd *cobra.Command, msg string) {
	fmt.Fprintf(os.Stderr, "usage error: %s\n\n", msg)
	_ = cmd.Usage()
	os.Exit(exitUsage)
}

// ─── Root command ─────────────────────────────────────────────────────────────

var jsonFlag bool

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "storesubmit",
		Short: "App store release — upload AAB/IPA, wait, submit, promote tracks, staged rollout",
		Long: `storesubmit wraps appctl and adb to provide a structured, scriptable interface
for Google Play and Apple App Store release workflows.

Every command that changes a store is real unless --dry-run is given (storesubmit
passes --yes to appctl); --dry-run only validates and prints the plan.

Every command supports --json for machine-readable output and exits with a
well-defined code: 0=success  1=fail  2=usage error  3=not-found.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.PersistentFlags().BoolVar(&jsonFlag, "json", false, "output structured JSON")

	root.AddCommand(
		newUploadCmd(),
		newWaitCmd(),
		newSubmitCmd(),
		newPromoteCmd(),
		newRolloutCmd(),
		newStatusCmd(),
		newDiagCmd(),
		newHistoryCmd(),
		newDiagnoseCmd(),
		newCheatsheetCmd(),
		newReleaseCmd(),
		newBuildCmd(),
		newSignCmd(),
		newVersionCmd(),
		newProjectCmd(),
		newKeystoreCmd(),
		newOnboardCmd(),
		newJobsCmd(),
		newDocsCmd(),
		newGuideCmd(),
		newSelfCmd(),
	)

	return root
}

// ─── upload ───────────────────────────────────────────────────────────────────

func newUploadCmd() *cobra.Command {
	var (
		path         string
		app          string
		track        string
		store        string
		status       string
		notes        string
		notesFile    string
		notesLang    string
		validateOnly bool
		dryRun       bool
	)

	cmd := &cobra.Command{
		Use:   "upload",
		Short: "Upload an AAB or IPA to the app store",
		Long: `Upload an Android App Bundle (.aab) or iOS archive (.ipa) to the
Google Play Store or Apple App Store via appctl.

The store is inferred from the file extension unless --store is provided.
Default track: internal (Google Play only).

Google Play: the bundle is uploaded to a track as one release and the edit is
committed. --status draft|completed (default completed; draft on production),
--notes/--notes-file/--notes-lang set the release notes.
Apple: the IPA is delivered with xcrun altool; afterwards run
'storesubmit wait' and 'storesubmit submit'. --validate-only asks Apple to
validate the IPA without delivering it.
--dry-run validates locally and sends nothing.

Examples:
  storesubmit upload --app com.example.app --path app-release.aab
  storesubmit upload --app venus --path MyApp.ipa --store apple
  storesubmit upload --app com.example.app --path app.aab --notes-file notes.txt --status draft
  storesubmit upload --app com.example.app --path app.aab --track beta --json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if path == "" {
				usageError(cmd, "--path is required")
			}
			if app == "" {
				usageError(cmd, "--app is required")
			}
			env := storesubmit.Upload(storesubmit.UploadParams{
				Path:         path,
				App:          app,
				Track:        track,
				Store:        store,
				Status:       status,
				Notes:        notes,
				NotesFile:    notesFile,
				NotesLang:    notesLang,
				ValidateOnly: validateOnly,
				DryRun:       dryRun,
			})
			emit(env, jsonFlag)
			return nil
		},
	}

	cmd.Flags().StringVar(&path, "path", "", "path to .aab or .ipa file (required)")
	cmd.Flags().StringVar(&app, "app", "", "app/bundle ID, e.g. com.example.myapp (required)")
	cmd.Flags().StringVar(&track, "track", "internal", "Google Play track: internal|alpha|beta|production")
	cmd.Flags().StringVar(&store, "store", "", "store: google|apple (auto-detected from file extension)")
	cmd.Flags().StringVar(&status, "status", "", "Google Play release status: draft|completed")
	cmd.Flags().StringVar(&notes, "notes", "", "Google Play release notes text (max 500 chars)")
	cmd.Flags().StringVar(&notesFile, "notes-file", "", "Google Play release notes file")
	cmd.Flags().StringVar(&notesLang, "notes-lang", "", "release notes language (default en-US)")
	cmd.Flags().BoolVar(&validateOnly, "validate-only", false, "Apple: validate the IPA with Apple instead of uploading")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "validate locally without uploading anything")

	return cmd
}

// ─── promote ──────────────────────────────────────────────────────────────────

func newPromoteCmd() *cobra.Command {
	var (
		app    string
		from   string
		to     string
		store  string
		status string
		dryRun bool
	)

	cmd := &cobra.Command{
		Use:   "promote",
		Short: "Promote a release from one track to another",
		Long: `Move the latest release on --from track to the --to track via appctl.

Examples:
  storesubmit promote --app com.example.app --from internal --to alpha
  storesubmit promote --app com.example.app --from alpha --to production --store google --json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if app == "" {
				usageError(cmd, "--app is required")
			}
			if from == "" || to == "" {
				usageError(cmd, "--from and --to are required")
			}
			env := storesubmit.Promote(storesubmit.PromoteParams{
				App:       app,
				FromTrack: from,
				ToTrack:   to,
				Store:     store,
				Status:    status,
				DryRun:    dryRun,
			})
			emit(env, jsonFlag)
			return nil
		},
	}

	cmd.Flags().StringVar(&app, "app", "", "app/bundle ID (required)")
	cmd.Flags().StringVar(&from, "from", "", "source track (required)")
	cmd.Flags().StringVar(&to, "to", "", "destination track (required)")
	cmd.Flags().StringVar(&store, "store", "google", "store: google (only Google Play has tracks)")
	cmd.Flags().StringVar(&status, "status", "", "release status on the destination: draft|completed")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "validate without actually promoting")

	return cmd
}

// ─── rollout ──────────────────────────────────────────────────────────────────

func newRolloutCmd() *cobra.Command {
	var (
		app        string
		track      string
		store      string
		percentage float64
		halt       bool
		dryRun     bool
	)

	cmd := &cobra.Command{
		Use:   "rollout",
		Short: "Set or halt a staged rollout percentage",
		Long: `Adjust the staged rollout percentage for a release, or halt it entirely.

Examples:
  storesubmit rollout --app com.example.app --percentage 10
  storesubmit rollout --app com.example.app --percentage 50 --track production
  storesubmit rollout --app com.example.app --halt
  storesubmit rollout --app com.example.app --percentage 100 --json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if app == "" {
				usageError(cmd, "--app is required")
			}
			if !halt && !cmd.Flags().Changed("percentage") {
				usageError(cmd, "--percentage or --halt is required")
			}
			env := storesubmit.Rollout(storesubmit.RolloutParams{
				App:        app,
				Track:      track,
				Store:      store,
				Percentage: percentage,
				Halt:       halt,
				DryRun:     dryRun,
			})
			emit(env, jsonFlag)
			return nil
		},
	}

	cmd.Flags().StringVar(&app, "app", "", "app/bundle ID (required)")
	cmd.Flags().StringVar(&track, "track", "production", "release track")
	cmd.Flags().StringVar(&store, "store", "google", "store: google|apple")
	cmd.Flags().Float64Var(&percentage, "percentage", 0, "rollout percentage, above 0 up to 100 (100 completes the rollout)")
	cmd.Flags().BoolVar(&halt, "halt", false, "halt the current staged rollout")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "validate without making changes")

	return cmd
}

// ─── wait ─────────────────────────────────────────────────────────────────────

func newWaitCmd() *cobra.Command {
	var (
		app      string
		version  string
		build    string
		timeout  time.Duration
		interval time.Duration
	)

	cmd := &cobra.Command{
		Use:   "wait",
		Short: "Wait until App Store Connect finished processing an uploaded build",
		Long: `Poll App Store Connect (via appctl builds wait) until the uploaded build has
processingState VALID. A build that is not listed yet is waited for too. Fails
when processing ends FAILED/INVALID or --timeout expires. Read-only.

Examples:
  storesubmit wait --app venus --version 2.4.0 --build 17
  storesubmit wait --app venus --version 2.4.0 --build 17 --timeout 45m --json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if app == "" {
				usageError(cmd, "--app is required")
			}
			if version == "" || build == "" {
				usageError(cmd, "--version and --build are required")
			}
			env := storesubmit.Wait(storesubmit.WaitParams{App: app, Version: version, Build: build, Timeout: timeout, Interval: interval})
			emit(env, jsonFlag)
			return nil
		},
	}

	cmd.Flags().StringVar(&app, "app", "", "app alias or App Store Connect id (required)")
	cmd.Flags().StringVar(&version, "version", "", "marketing version, e.g. 2.4.0 (required)")
	cmd.Flags().StringVar(&build, "build", "", "build number (required)")
	cmd.Flags().DurationVar(&timeout, "timeout", 45*time.Minute, "give up after this long")
	cmd.Flags().DurationVar(&interval, "interval", 30*time.Second, "poll interval")

	return cmd
}

// ─── submit ───────────────────────────────────────────────────────────────────

func newSubmitCmd() *cobra.Command {
	var (
		app          string
		version      string
		build        string
		whatsNew     string
		whatsNewFile string
		skipWhatsNew bool
		locales      []string
		phased       bool
		releaseType  string
		encryption   bool
		dryRun       bool
	)

	cmd := &cobra.Command{
		Use:   "submit",
		Short: "Submit a processed build to App Store review",
		Long: `Submit an App Store version for review via appctl submit: set What's New,
attach the VALID build, answer export compliance when needed, optionally enable
phased release, then create and submit the review submission. Only a version in
PREPARE_FOR_SUBMISSION is touched. Run 'storesubmit wait' first.

--dry-run runs only read-only checks and shows the plan.

Examples:
  storesubmit submit --app venus --version 2.4.0 --build 17 --whats-new-file notes.txt --dry-run
  storesubmit submit --app venus --version 2.4.0 --build 17 --whats-new-file notes.txt --phased-release --release-type MANUAL`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if app == "" {
				usageError(cmd, "--app is required")
			}
			if version == "" || build == "" {
				usageError(cmd, "--version and --build are required")
			}
			env := storesubmit.Submit(storesubmit.SubmitParams{
				App: app, Version: version, Build: build,
				WhatsNew: whatsNew, WhatsNewFile: whatsNewFile, SkipWhatsNew: skipWhatsNew,
				Locales: locales, PhasedRelease: phased, ReleaseType: releaseType,
				UsesNonExemptEncryption: encryption, DryRun: dryRun,
			})
			emit(env, jsonFlag)
			return nil
		},
	}

	cmd.Flags().StringVar(&app, "app", "", "app alias or App Store Connect id (required)")
	cmd.Flags().StringVar(&version, "version", "", "marketing version, e.g. 2.4.0 (required)")
	cmd.Flags().StringVar(&build, "build", "", "build number (required)")
	cmd.Flags().StringVar(&whatsNewFile, "whats-new-file", "", "file with the What's New text")
	cmd.Flags().StringVar(&whatsNew, "whats-new", "", "What's New text")
	cmd.Flags().BoolVar(&skipWhatsNew, "skip-whats-new", false, "do not set What's New (first release)")
	cmd.Flags().StringSliceVar(&locales, "locale", nil, "locale(s) for What's New (default en-US; repeatable)")
	cmd.Flags().BoolVar(&phased, "phased-release", false, "enable phased release")
	cmd.Flags().StringVar(&releaseType, "release-type", "", "MANUAL or AFTER_APPROVAL")
	cmd.Flags().BoolVar(&encryption, "uses-non-exempt-encryption", false, "export compliance answer if the build has none")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "read-only checks and plan; do not submit")

	return cmd
}

// ─── status ───────────────────────────────────────────────────────────────────

func newStatusCmd() *cobra.Command {
	var (
		app   string
		store string
		track string
	)

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Query current release status for an app",
		Long: `Show the release status for each track of an app.

Examples:
  storesubmit status --app com.example.app
  storesubmit status --app com.example.app --track production
  storesubmit status --app com.example.app --store apple --json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if app == "" {
				usageError(cmd, "--app is required")
			}
			env := storesubmit.Status(storesubmit.StatusParams{
				App:   app,
				Store: store,
				Track: track,
			})
			emit(env, jsonFlag)
			return nil
		},
	}

	cmd.Flags().StringVar(&app, "app", "", "app/bundle ID (required)")
	cmd.Flags().StringVar(&store, "store", "google", "store: google|apple")
	cmd.Flags().StringVar(&track, "track", "", "filter to a specific track (default: all)")

	return cmd
}

// ─── diag ─────────────────────────────────────────────────────────────────────

func newDiagCmd() *cobra.Command {
	var app string
	cmd := &cobra.Command{
		Use:   "diag",
		Short: "Check required tools and credentials",
		Long: `Verify that the required tools (adb, appctl; xcrun is optional and only
needed for Apple uploads) are available on PATH and report which of the
environment variables appctl reads are set: ASC_KEY_FILE, ASC_KEY_ID,
ASC_ISSUER_ID, PLAY_KEY_FILE. Values are never printed.

Examples:
  storesubmit diag
  storesubmit diag --app weekend-playbook --json   # also runs: appctl diagnose weekend-playbook

With --app, the app-level checks (store credentials, registry, store state,
signing, age rating, ...) come from "appctl diagnose <app>"; its complete
envelope is embedded as result.appctl_diagnose.envelope and a failing verdict
makes diag fail with appctl's exit code.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			result := storesubmit.DiagApp(app)

			if jsonFlag {
				var env storesubmit.Envelope
				if result.AllOK {
					env = storesubmit.NewPass(result)
				} else {
					env = storesubmit.NewFail("diag_failed",
						"one or more required tools are missing",
						"install missing tools and re-run: storesubmit diag")
					if result.Appctl != nil && result.Appctl.Verdict == "fail" {
						env = storesubmit.NewFail("diag_failed", "appctl diagnose reported failing checks",
							"read result.appctl_diagnose.envelope: result.likely_causes and error.next_actions")
						env.Error.ExitCode = result.Appctl.ExitCode
						var inner struct {
							Error json.RawMessage `json:"error"`
						}
						if json.Unmarshal(result.Appctl.Envelope, &inner) == nil {
							env.Error.Appctl = inner.Error
						}
					}
					// Embed the partial result even on failure.
					raw, _ := json.Marshal(result)
					env.Result = raw
				}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(env)
				os.Exit(storesubmit.ExitCodeFor(env))
			}

			// Human-readable output.
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "TOOL\tAVAILABLE\tPATH\tVERSION")
			for _, t := range result.Tools {
				avail := "no"
				if t.Available {
					avail = "yes"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", t.Name, avail, t.Path, t.Version)
			}
			_ = w.Flush()

			fmt.Println()
			w2 := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w2, "ENV VAR\tPRESENT\tFILE\tHINT")
			for _, e := range result.Env {
				present := "no"
				if e.Present {
					present = "yes"
				}
				file := "-"
				if e.FileOK != nil {
					file = "missing"
					if *e.FileOK {
						file = "ok"
					}
				}
				fmt.Fprintf(w2, "%s\t%s\t%s\t%s\n", e.Name, present, file, e.Hint)
			}
			_ = w2.Flush()

			fmt.Println()
			if !result.EnvOK {
				fmt.Println("Note: some variables are unset or point to a missing file; appctl then falls back to its built-in defaults.")
			}
			if result.AllOK {
				fmt.Println("All required tools OK.")
				os.Exit(exitOK)
			}
			fmt.Fprintln(os.Stderr, "One or more required tools are missing.")
			os.Exit(exitFail)
			return nil
		},
	}
	cmd.Flags().StringVar(&app, "app", "", "also run `appctl diagnose <app>` for app-level checks")
	return cmd
}

// ─── cheatsheet ───────────────────────────────────────────────────────────────

func newCheatsheetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "cheatsheet",
		Short: "Print a compact quick-reference",
		Long:  "Print a concise reference for all storesubmit commands and common flag patterns.",
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Print(`
╔══════════════════════════════════════════════════════════════════╗
║                   storesubmit  cheatsheet                        ║
╚══════════════════════════════════════════════════════════════════╝

UPLOAD ─────────────────────────────────────────────────────────────
  # Android — upload AAB to internal track
  storesubmit upload --app com.example.app --path app.aab

  # Android — upload to beta
  storesubmit upload --app com.example.app --path app.aab --track beta

  # Android — release notes and a draft production release
  storesubmit upload --app com.example.app --path app.aab --track production \
    --status draft --notes-file notes.txt

  # iOS — deliver the IPA to App Store Connect (xcrun altool)
  storesubmit upload --app venus --path MyApp.ipa --store apple

  # iOS — only ask Apple to validate the IPA
  storesubmit upload --app venus --path MyApp.ipa --store apple --validate-only

  # Dry-run (local checks, nothing sent)
  storesubmit upload --app com.example.app --path app.aab --dry-run

WAIT / SUBMIT (App Store) ──────────────────────────────────────────
  # Wait until the uploaded build is VALID
  storesubmit wait --app venus --version 2.4.0 --build 17

  # Plan, then submit for review
  storesubmit submit --app venus --version 2.4.0 --build 17 \
    --whats-new-file notes.txt --dry-run
  storesubmit submit --app venus --version 2.4.0 --build 17 \
    --whats-new-file notes.txt --phased-release --release-type MANUAL

PROMOTE ────────────────────────────────────────────────────────────
  storesubmit promote --app com.example.app --from internal --to alpha
  storesubmit promote --app com.example.app --from alpha --to production

ROLLOUT ────────────────────────────────────────────────────────────
  # Set rollout to 10%
  storesubmit rollout --app com.example.app --percentage 10

  # Increase to 50%, targeting a specific track
  storesubmit rollout --app com.example.app --percentage 50 --track production

  # Complete rollout (100%)
  storesubmit rollout --app com.example.app --percentage 100

  # Halt rollout
  storesubmit rollout --app com.example.app --halt

STATUS ─────────────────────────────────────────────────────────────
  storesubmit status --app com.example.app
  storesubmit status --app com.example.app --track production
  storesubmit status --app com.example.app --store apple

DIAGNOSTICS ────────────────────────────────────────────────────────
  storesubmit diag           # human-readable tool + env check
  storesubmit diag --json    # structured JSON output

JSON OUTPUT ────────────────────────────────────────────────────────
  Add --json to any command for machine-readable output:
  {
    "schema_version": "1",
    "verdict": "pass|fail",
    "result": { ... },        // on pass
    "error": {                // on fail
      "code":       "...",
      "message":    "...",
      "suggestion": "..."
    }
  }

EXIT CODES ─────────────────────────────────────────────────────────
  0  success
  1  failure
  2  usage / bad flags
  3  file or resource not found

REQUIRED ENV VARS ──────────────────────────────────────────────────
  (read by appctl; storesubmit diag reports which are set, never their values)
  ASC_KEY_FILE    # path to the App Store Connect .p8 private key
  ASC_KEY_ID      # App Store Connect API key ID
  ASC_ISSUER_ID   # App Store Connect issuer UUID
  PLAY_KEY_FILE   # path to the Google Play service-account JSON

MORE HELP ──────────────────────────────────────────────────────────
  storesubmit help <command>
  storesubmit <command> --help
`)
		},
	}
}

// ─── Entry point ──────────────────────────────────────────────────────────────

func main() {
	root := newRootCmd()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitFail)
	}
}

// ─── history / diagnose (appctl pass-through) ────────────────────────────────

// passthroughCmd forwards every argument to `appctl <name>` and prints
// appctl's envelope byte for byte. The exit code is appctl's own (0 ok,
// 1 failure, 2 usage, 3 not found, 4 auth, 5 precondition, 6 retryable,
// 7 partial).
func passthroughCmd(name, short, long string, aliases ...string) *cobra.Command {
	return &cobra.Command{
		Use:                name + " [app] [appctl flags]",
		Aliases:            aliases,
		Short:              short,
		Long:               long,
		DisableFlagParsing: true,
		Run: func(cmd *cobra.Command, args []string) {
			for _, a := range args {
				if a == "-h" || a == "--help" {
					_ = cmd.Help()
					return
				}
			}
			raw, exit, fail := storesubmit.Passthrough(append([]string{name}, args...)...)
			if fail != nil {
				emit(*fail, true)
				return
			}
			fmt.Println(strings.TrimRight(string(raw), "\n"))
			os.Exit(exit)
		},
	}
}

func newHistoryCmd() *cobra.Command {
	return passthroughCmd("history", "Publishing history timeline (appctl history)",
		`Runs "appctl history" and returns appctl's v2 envelope unchanged: one merged,
newest-first timeline from the App Store, Google Play and appctl's journal, with a
summary of the last release per store, what is in flight and the last failure.
The exit code is appctl's (7 = one source failed, partial result).

Examples:
  storesubmit history weekend-playbook
  storesubmit history iss-spotter --store google --since 30d --limit 20`)
}

func newDiagnoseCmd() *cobra.Command {
	return passthroughCmd("diagnose", "Diagnose publishing problems (appctl diagnose)",
		`Runs "appctl diagnose" and returns appctl's v2 envelope unchanged: ordered
read-only checks with ranked likely causes and next actions. The exit code is
appctl's (5 precondition/failing checks, 4 auth).

Examples:
  storesubmit diagnose weekend-playbook
  storesubmit diagnose iss-spotter --aab app.aab
  storesubmit diagnose --from-error "<error text>"`, "doctor")
}

// ─── release automation (appctl pass-through) ────────────────────────────────

func newReleaseCmd() *cobra.Command {
	return passthroughCmd("release", "One-command release orchestration (appctl release run|resume|runs|abort|verify|status)",
		`Forwards to "appctl release ..." and returns appctl's v2 envelope unchanged.
"release run <app> --version X" prints a plan; add --yes to execute. A step only a
human can do exits 5 with error HUMAN_ACTION_REQUIRED and result.blocked; do the
listed commands, then "release resume <run-id> --yes".

Examples:
  storesubmit release run weekend-playbook --version 1.1.1 --notes-file notes.txt
  storesubmit release resume <run-id> --yes
  storesubmit release verify cabinet-doors`)
}

func newBuildCmd() *cobra.Command {
	return passthroughCmd("build", "Build and verify artifacts (appctl build android|ios|log)",
		"Forwards to \"appctl build ...\": AAB (tests, bundleRelease, signer verification) and unsigned iOS archives, as tracked jobs (--detach).")
}

func newSignCmd() *cobra.Command {
	return passthroughCmd("sign", "Sign an iOS archive on the signing host (appctl sign ios)",
		"Forwards to \"appctl sign ios\": export on the signing host with automatic signing and the ASC API key; --check-host tests the keychain first.")
}

func newVersionCmd() *cobra.Command {
	return passthroughCmd("version", "Repo vs store versions and version bump (appctl version show|bump)",
		"Forwards to \"appctl version ...\": next free versionCode/build, collisions, and the file edits of a bump.")
}

func newProjectCmd() *cobra.Command {
	return passthroughCmd("project", "Per-app project profile (appctl project show|init|set|check)",
		"Forwards to \"appctl project ...\": repo, build and signing facts per app, and the preflight check.")
}

func newKeystoreCmd() *cobra.Command {
	return passthroughCmd("keystore", "Find, verify and unlock the Android upload keystore (appctl keystore ...)",
		"Forwards to \"appctl keystore ...\". Passwords are never printed: only the NAME of the variable that opens the keystore.")
}

func newOnboardCmd() *cobra.Command {
	return passthroughCmd("onboard", "First-release checklist and console-only human steps (appctl onboard)",
		"Forwards to \"appctl onboard <app>\".")
}

func newJobsCmd() *cobra.Command {
	return passthroughCmd("jobs", "Tracked background jobs (appctl jobs list|status|logs|wait|cancel)",
		"Forwards to \"appctl jobs ...\": use instead of pkill or tailing raw logs.")
}

func newDocsCmd() *cobra.Command {
	return passthroughCmd("docs", "The appctl manual (appctl docs --all|--json|--coverage|--frictions)",
		"Forwards to \"appctl docs ...\".")
}

func newGuideCmd() *cobra.Command {
	return passthroughCmd("guide", "appctl guides and long help (appctl guide <topic|command>)",
		"Forwards to \"appctl guide ...\" (alias of appctl help): release-ios, release-android, human-steps, frictions, ...")
}

func newSelfCmd() *cobra.Command {
	return passthroughCmd("self", "Install and verify appctl across the fleet (appctl self install|rollback|rollout|status)",
		"Forwards to \"appctl self ...\": cross-build, install with a rollback point, login-shell PATH verification (--fix-path), Windows hosts, and \"self status --hosts all\" to see which hosts are behind.")
}
