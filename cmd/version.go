package cmd

import (
	"encoding/json"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	versionCmd.Flags().String("format", "text", "Output format (text|json)")
	rootCmd.AddCommand(versionCmd)

	// Cobra only registers --version when Version is non-empty, so leaving this
	// unset would make `issues --version` fail with "unknown flag" even though
	// the version subcommand works. --version reports exactly what the link step
	// said; the VCS fallback is reserved for `issues version`, because otherwise
	// a plain `go build` in this repo would print a hash instead of "dev" and
	// hide the fact that nobody injected a version.
	rootCmd.Version = version
	if commit != "none" {
		rootCmd.Version += " (" + commit + ")"
	}
}

// version and commit are injected by the Makefile with -X at link time:
//
//	go build -ldflags "-X github.com/steviee/git-issues/cmd.version=$(VERSION) ..."
//
// "dev" and "none" mean the binary was built without a link step, such as by
// "go build ./cmd/issues" or "go run". They must stay variables assigned to a
// cobra field; a constant or an inlined copy would be optimised away and the
// injected value would silently never appear.
var (
	version = "dev"
	commit  = "none"
)

// versionFormats is the output set for version. Unlike list there is no bare
// ID form.
var versionFormats = []string{"text", "json"}

// buildInfo is the --format json payload. Fields are fixed and always present.
type buildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	GoVersion string `json:"go_version"`
	Modified  bool   `json:"modified"`
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show version, commit and build information",
	Long: "Show the version, commit and Go build information. Without a link-time " +
		"version, Go's built-in VCS stamping is used as a fallback, so a plain " +
		"\"go build ./cmd/issues\" still reports a revision. Read-only.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		format, _ := cmd.Flags().GetString("format")
		if !contains(versionFormats, format) {
			return fmt.Errorf("invalid format %q, must be one of: %s", format, strings.Join(versionFormats, ", "))
		}

		info := collectBuildInfo()

		if format == "json" {
			data, err := json.MarshalIndent(info, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}

		fmt.Printf("issues %s\n", info.Version)
		if info.Commit != "" {
			fmt.Printf("Commit:   %s\n", info.Commit)
		}
		fmt.Printf("Go:       %s\n", info.GoVersion)
		if info.Modified {
			fmt.Printf("Modified: true (working tree was dirty at build time)\n")
		}
		return nil
	},
}

// collectBuildInfo resolves the version, falling back to Go's built-in VCS
// stamping when the link step did not inject one. debug.ReadBuildInfo needs no
// extra dependency and is populated for module-aware builds since Go 1.18.
func collectBuildInfo() buildInfo {
	info := buildInfo{
		Version:   version,
		Commit:    commit,
		GoVersion: runtime.Version(),
	}

	build, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}

	var revision string
	for _, setting := range build.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			info.Modified = setting.Value == "true"
		}
	}

	if revision == "" {
		return info
	}

	// Go 1.24+ stamps main module builds as "(devel)"; that is not a version,
	// so the stamped revision becomes the human-facing version too.
	if info.Version == "dev" || info.Version == "(devel)" {
		info.Version = revision
	}
	if info.Commit == "none" {
		if len(revision) >= 7 {
			info.Commit = revision[:7]
		} else {
			info.Commit = revision
		}
	}

	return info
}
