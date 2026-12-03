package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	staleCmd.Flags().Int("days", 30, "List issues not updated in at least N days")
	staleCmd.Flags().String("status", "", "Filter by status (open|in-progress|closed|wontfix|all; default open and in-progress)")
	staleCmd.Flags().String("format", "text", "Output format (text|json)")
	rootCmd.AddCommand(staleCmd)
}

// staleNow is the clock. Tests replace it so the day boundary is asserted at
// a fixed date instead of depending on when the suite runs. It must stay a
// variable: a const or an inlined time.Now() call would make tests flaky.
var staleNow = time.Now

// staleFormats is the output set for stale. It matches list text table and
// json, but has no ids form: the point is to read the stale set, and ids is
// better served by list --sort updated.
var staleFormats = []string{"text", "json"}

var staleCmd = &cobra.Command{
	Use:   "stale",
	Short: "List issues not updated in N days",
	Long: "Find issues that have gone quiet, which usually means work was abandoned or the " +
		"issue was forgotten. updated has day precision only, so the comparison is between " +
		"calendar dates: an issue is stale when today minus its updated date is at least " +
		"--days. The default set is open and in-progress; --status overrides it, including " +
		"all. Output is oldest first and reuses the list table. Read-only: no files are " +
		"modified or staged.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		days, _ := cmd.Flags().GetInt("days")
		format, _ := cmd.Flags().GetString("format")
		status, _ := cmd.Flags().GetString("status")

		if days <= 0 {
			return fmt.Errorf("invalid --days %d, must be > 0", days)
		}
		if !contains(staleFormats, format) {
			return fmt.Errorf("invalid format %q, must be one of: %s", format, strings.Join(staleFormats, ", "))
		}
		if status != "" && !contains(validStatusFilters, status) {
			return fmt.Errorf("invalid status %q, must be one of: %s", status, strings.Join(validStatusFilters, ", "))
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		issues, err := issue.LoadAll(issuesDir)
		if err != nil {
			return err
		}

		now := staleNow()

		issueMap := make(map[int]*issue.Issue, len(issues))
		for _, iss := range issues {
			issueMap[iss.ID] = iss
		}

		var stale []*issue.Issue
		for _, iss := range issues {
			switch {
			case status == "all":
				// Every status is eligible.
			case status != "":
				if iss.Status != status {
					continue
				}
			case iss.Status != issue.StatusOpen && iss.Status != issue.StatusInProgress:
				// Default set: only work that is still pending.
				continue
			}

			idle, err := daysIdle(iss.Updated, now)
			if err != nil {
				// A bad date is a data defect for issues check to report, not a
				// reason to abort the whole scan.
				fmt.Fprintf(os.Stderr, "Warning: skipping #%d: %v\n", iss.ID, err)
				continue
			}
			if idle >= days {
				stale = append(stale, iss)
			}
		}

		sort.SliceStable(stale, func(i, j int) bool {
			if stale[i].Updated != stale[j].Updated {
				return stale[i].Updated < stale[j].Updated
			}
			return stale[i].ID < stale[j].ID
		})

		if format == "json" {
			// Non-nil so an empty result marshals as [] instead of null.
			if stale == nil {
				stale = []*issue.Issue{}
			}
			data, err := json.MarshalIndent(stale, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}

		if len(stale) == 0 {
			fmt.Printf("No stale issues found (not updated in %d+ days).\n", days)
			return nil
		}

		printTable(stale, issueMap, filterOptions{status: "all"})
		return nil
	},
}

// daysIdle reports whole calendar days between an updated date and now. Both
// sides are reduced to midnight so a late-evening update is not counted as
// idle for part of a day; updated has day precision, so sub-day differences
// do not exist.
func daysIdle(updated string, now time.Time) (int, error) {
	parsed, err := time.Parse("2006-01-02", updated)
	if err != nil {
		return 0, fmt.Errorf("invalid updated date %q, must be YYYY-MM-DD", updated)
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	updatedDay := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)

	return int(today.Sub(updatedDay).Hours() / 24), nil
}
