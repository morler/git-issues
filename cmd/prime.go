package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	primeCmd.Flags().String("format", "text", "Output format (text|json)")
	primeCmd.Flags().Int("max-lines", 40, "Truncate text output to this many lines (0 for no limit)")
	rootCmd.AddCommand(primeCmd)
}

// primeFormats is the output set for prime. It matches list and stats in
// offering text and json, but has no ids form: prime prints context, not a
// machine list. --max-lines applies to text only, because truncating JSON
// would produce a document jq cannot read.
var primeFormats = []string{"text", "json"}

// primeReport is the --format json payload. Field names are fixed; counts are
// always present, so an empty database yields zeros rather than missing
// fields. Next is a pointer so an empty result is null, not a zero issue that
// looks real.
type primeReport struct {
	Next         *issue.Issue   `json:"next"`
	ReadyCount   int            `json:"ready_count"`
	BlockedCount int            `json:"blocked_count"`
	ByStatus     map[string]int `json:"by_status"`
}

var primeCmd = &cobra.Command{
	Use:   "prime",
	Short: "Print a compact session-start context",
	Long: "Print the context an agent needs before the first command: the schema, the next " +
		"actionable issue, ready and blocked counts, status counts and the three-step workflow, " +
		"in under 40 lines by default. It is fixed output, not a generated summary: the same " +
		"database always gives the same lines. The next candidate reuses next's rule through " +
		"issue.ReadyIssues and sortIssues, and the counts reuse stats through buildStats, so " +
		"prime cannot drift from those commands. It does not read .issues/.agent.md and embeds " +
		"no documentation; the last line points at that file for the full context. Read-only: " +
		"no files are modified or staged, and there is no memory system and no hook: wiring " +
		"prime into a SessionStart is the caller's own configuration.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		format, _ := cmd.Flags().GetString("format")
		maxLines, _ := cmd.Flags().GetInt("max-lines")

		if !contains(primeFormats, format) {
			return fmt.Errorf("invalid format %q, must be one of: %s", format, strings.Join(primeFormats, ", "))
		}
		if maxLines < 0 {
			return fmt.Errorf("invalid --max-lines %d, must be >= 0", maxLines)
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		issues, err := issue.LoadAll(issuesDir)
		if err != nil {
			return err
		}

		report := buildPrime(issues)

		if format == "json" {
			data, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}

		lines := primeLines(report)
		if maxLines > 0 && len(lines) > maxLines {
			// The hint replaces the last line, so the total still fits maxLines.
			lines = lines[:maxLines-1]
			lines = append(lines, "… truncated; run issues prime --max-lines 0 for the full view")
		}

		fmt.Println(strings.Join(lines, "\n"))
		return nil
	},
}

// buildPrime computes the report. It reuses buildStats so Ready, Blocked and
// ByStatus are the same numbers stats prints, and issue.ReadyIssues plus
// sortIssues so Next is the same issue next would pick.
func buildPrime(issues []*issue.Issue) primeReport {
	stats := buildStats(issues, 0)

	report := primeReport{
		ReadyCount:   stats.Ready,
		BlockedCount: stats.Blocked,
		ByStatus:     stats.ByStatus,
	}

	ready := issue.ReadyIssues(issues)
	sortIssues(ready, "priority")
	if len(ready) > 0 {
		report.Next = ready[0]
	}

	return report
}

// primeLines renders the fixed text layout. Status counts use the same fixed
// order as stats, so a missing status prints as 0 and the layout is stable.
func primeLines(report primeReport) []string {
	lines := []string{
		"git-issues prime",
		"schema: status open|in-progress|closed|wontfix; priority low|medium|high|critical",
		"",
		"Next",
	}

	if report.Next != nil {
		lines = append(lines, fmt.Sprintf("  #%d  %s [%s, %s]",
			report.Next.ID, report.Next.Title, report.Next.Status, report.Next.Priority))
	} else {
		lines = append(lines, "  No actionable issues found.")
	}

	lines = append(lines,
		"",
		fmt.Sprintf("Ready:   %d", report.ReadyCount),
		fmt.Sprintf("Blocked: %d", report.BlockedCount),
		"",
		"Status",
	)

	for _, status := range statStatuses {
		lines = append(lines, fmt.Sprintf("  %s%d", padRight(status, 20), report.ByStatus[status]))
	}

	lines = append(lines,
		"",
		"Workflow",
		"  1. issues next   -> unblocked, highest-priority work",
		"  2. issues claim  -> mark it in-progress",
		"  3. issues done   -> close it",
		"",
		"Full context: .issues/.agent.md",
	)

	return lines
}
