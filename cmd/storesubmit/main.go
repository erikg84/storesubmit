// storesubmit — App Store submission CLI
// Uploads AAB/IPA, promotes tracks, manages staged rollouts, and checks status.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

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
			if env.Error.Suggestion != "" {
				fmt.Fprintf(os.Stderr, "  hint: %s\n", env.Error.Suggestion)
			}
		}
	}

	if env.Verdict == "pass" {
		os.Exit(exitOK)
	}
	// Distinguish not-found vs generic failure based on error code.
	if env.Error != nil && (env.Error.Code == "file_not_found" || env.Error.Code == "not_found") {
		os.Exit(exitNotFound)
	}
	if env.Error != nil && (env.Error.Code == "missing_app" || env.Error.Code == "missing_path" ||
		env.Error.Code == "missing_tracks" || env.Error.Code == "invalid_percentage") {
		os.Exit(exitUsage)
	}
	os.Exit(exitFail)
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
		Short: "App store submission — upload AAB/IPA, promote tracks, staged rollout",
		Long: `storesubmit wraps appctl and adb to provide a structured, scriptable interface
for Google Play and Apple App Store submission workflows.

Every command supports --json for machine-readable output and exits with a
well-defined code: 0=success  1=fail  2=usage error  3=not-found.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.PersistentFlags().BoolVar(&jsonFlag, "json", false, "output structured JSON")

	root.AddCommand(
		newUploadCmd(),
		newPromoteCmd(),
		newRolloutCmd(),
		newStatusCmd(),
		newDiagCmd(),
		newCheatsheetCmd(),
	)

	return root
}

// ─── upload ───────────────────────────────────────────────────────────────────

func newUploadCmd() *cobra.Command {
	var (
		path   string
		app    string
		track  string
		store  string
		dryRun bool
	)

	cmd := &cobra.Command{
		Use:   "upload",
		Short: "Upload an AAB or IPA to the app store",
		Long: `Upload an Android App Bundle (.aab) or iOS archive (.ipa) to the
Google Play Store or Apple App Store via appctl.

The store is inferred from the file extension unless --store is provided.
Default track: internal.

Examples:
  storesubmit upload --app com.example.app --path app-release.aab
  storesubmit upload --app com.example.app --path MyApp.ipa --store apple --track testflight
  storesubmit upload --app com.example.app --path app.aab --track beta --json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if path == "" {
				usageError(cmd, "--path is required")
			}
			if app == "" {
				usageError(cmd, "--app is required")
			}
			env := storesubmit.Upload(storesubmit.UploadParams{
				Path:   path,
				App:    app,
				Track:  track,
				Store:  store,
				DryRun: dryRun,
			})
			emit(env, jsonFlag)
			return nil
		},
	}

	cmd.Flags().StringVar(&path, "path", "", "path to .aab or .ipa file (required)")
	cmd.Flags().StringVar(&app, "app", "", "app/bundle ID, e.g. com.example.myapp (required)")
	cmd.Flags().StringVar(&track, "track", "internal", "release track: internal|alpha|beta|production|testflight")
	cmd.Flags().StringVar(&store, "store", "", "store: google|apple (auto-detected from file extension)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "validate without actually uploading")

	return cmd
}

// ─── promote ──────────────────────────────────────────────────────────────────

func newPromoteCmd() *cobra.Command {
	var (
		app    string
		from   string
		to     string
		store  string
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
				DryRun:    dryRun,
			})
			emit(env, jsonFlag)
			return nil
		},
	}

	cmd.Flags().StringVar(&app, "app", "", "app/bundle ID (required)")
	cmd.Flags().StringVar(&from, "from", "", "source track (required)")
	cmd.Flags().StringVar(&to, "to", "", "destination track (required)")
	cmd.Flags().StringVar(&store, "store", "google", "store: google|apple")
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
	cmd.Flags().Float64Var(&percentage, "percentage", 0, "rollout percentage 0–100")
	cmd.Flags().BoolVar(&halt, "halt", false, "halt the current staged rollout")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "validate without making changes")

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
	cmd := &cobra.Command{
		Use:   "diag",
		Short: "Check required tools and credentials",
		Long: `Verify that all required tools (adb, appctl) are available on PATH
and that all necessary environment variables are set.

Examples:
  storesubmit diag
  storesubmit diag --json`,
		RunE: func(_ *cobra.Command, _ []string) error {
			result := storesubmit.Diag()

			if jsonFlag {
				var env storesubmit.Envelope
				if result.AllOK {
					env = storesubmit.NewPass(result)
				} else {
					env = storesubmit.NewFail("diag_failed",
						"one or more required tools are missing",
						"install missing tools and re-run: storesubmit diag")
					// Embed the partial result even on failure.
					raw, _ := json.Marshal(result)
					env.Result = raw
				}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(env)
				if result.AllOK {
					os.Exit(exitOK)
				}
				os.Exit(exitFail)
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
			fmt.Fprintln(w2, "ENV VAR\tPRESENT\tHINT")
			for _, e := range result.Env {
				present := "no"
				if e.Present {
					present = "yes"
				}
				fmt.Fprintf(w2, "%s\t%s\t%s\n", e.Name, present, e.Hint)
			}
			_ = w2.Flush()

			fmt.Println()
			if result.AllOK {
				fmt.Println("All required tools OK.")
				os.Exit(exitOK)
			}
			fmt.Fprintln(os.Stderr, "One or more required tools are missing.")
			os.Exit(exitFail)
			return nil
		},
	}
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

  # iOS — upload IPA to TestFlight
  storesubmit upload --app com.example.app --path MyApp.ipa \
    --store apple --track testflight

  # Dry-run (no actual upload)
  storesubmit upload --app com.example.app --path app.aab --dry-run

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
  GOOGLE_APPLICATION_CREDENTIALS   # path to service-account JSON (Google Play)
  APPSTORE_CONNECT_API_KEY         # key ID (App Store Connect)
  APPSTORE_CONNECT_ISSUER_ID       # issuer UUID (App Store Connect)
  APPSTORE_CONNECT_KEY_FILE        # path to .p8 private key (App Store Connect)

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
