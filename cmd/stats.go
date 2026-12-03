package cmd

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	statsCmd.Flags().Int("label-limit", 10, "Show only the N most common labels (0 for all)")
	statsCmd.Flags().String("format", "text", "Output format (text|json)")
	rootCmd.AddCommand(statsCmd)
}

// statsFormats is the output set for stats. It deliberately differs from
// list's table|json|ids: stats has nothing to render as a bare ID list, and
// its default human form is plain text.
var statsFormats = []string{"text", "json"}

// statStatuses fixes the status order so an empty bucket still prints, which
// keeps the table stable as issues are opened and closed.
var statStatuses = []string{issue.StatusOpen, issue.StatusInProgress, issue.StatusClosed, issue.StatusWontfix}

// statPriorities fixes the priority order, highest first.
var statPriorities = []string{"critical", "high", "medium", "low"}

// labelStat is one label and how many issues carry it.
type labelStat struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// statsReport is the full --format json payload. Field names are fixed; the
// counts are always present, so an empty database yields zeros rather than
// missing or null fields.
type statsReport struct {
	Total      int            `json:"total"`
	ByStatus   map[string]int `json:"by_status"`
	ByPriority map[string]int `json:"by_priority"`
	ByLabel    []labelStat    `json:"by_label"`
	Ready      int            `json:"ready"`
	Blocked    int            `json:"blocked"`
	Deferred   int            `json:"deferred"`
}

var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Show status, priority and label breakdowns",
	Long: "Count issues by status, priority and label, plus how many are ready " +
		"and how many are blocked. Ready and blocked use the same dependency " +
		"rule as next: an open or in-progress issue with an open or in-progress " +
		"depends-on is blocked, everything else open is ready. Read-only; no " +
		"files are modified and nothing is staged.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		format, _ := cmd.Flags().GetString("format")
		labelLimit, _ := cmd.Flags().GetInt("label-limit")

		if !contains(statsFormats, format) {
			return fmt.Errorf("invalid format %q, must be one of: %s", format, strings.Join(statsFormats, ", "))
		}
		if labelLimit < 0 {
			return fmt.Errorf("invalid --label-limit %d, must be >= 0", labelLimit)
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		issues, err := issue.LoadAll(issuesDir)
		if err != nil {
			return err
		}

		report := buildStats(issues, labelLimit)

		if format == "json" {
			data, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}

		printStats(report)
		return nil
	},
}

// buildStats computes the report from one issue load. Counts bucket by every
// known status and priority so a missing value still prints as 0.
func buildStats(issues []*issue.Issue, labelLimit int) statsReport {
	issueMap := make(map[int]*issue.Issue, len(issues))
	for _, iss := range issues {
		issueMap[iss.ID] = iss
	}

	report := statsReport{
		Total:      len(issues),
		ByStatus:   make(map[string]int, len(statStatuses)),
		ByPriority: make(map[string]int, len(statPriorities)),
	}
	for _, status := range statStatuses {
		report.ByStatus[status] = 0
	}
	for _, priority := range statPriorities {
		report.ByPriority[priority] = 0
	}

	labelCounts := make(map[string]int)
	for _, iss := range issues {
		report.ByStatus[iss.Status]++
		report.ByPriority[iss.Priority]++

		for _, label := range iss.Labels {
			labelCounts[label]++
		}

		// Status is checked before isReady so closed issues are neither ready
		// nor blocked; they are not pending work.
		if iss.Status != issue.StatusOpen && iss.Status != issue.StatusInProgress {
			continue
		}

		// deferred is neither ready nor blocked: it is hidden until its own
		// read-time wake-up, and that is a separate bucket from blocked.
		if issue.DeferredOn(iss, time.Now()) {
			report.Deferred++
			continue
		}
		if issue.IsReady(iss, issueMap) {
			report.Ready++
		} else {
			report.Blocked++
		}
	}

	for label, count := range labelCounts {
		report.ByLabel = append(report.ByLabel, labelStat{Label: label, Count: count})
	}
	sort.Slice(report.ByLabel, func(i, j int) bool {
		if report.ByLabel[i].Count != report.ByLabel[j].Count {
			return report.ByLabel[i].Count > report.ByLabel[j].Count
		}
		return report.ByLabel[i].Label < report.ByLabel[j].Label
	})
	if labelLimit > 0 && len(report.ByLabel) > labelLimit {
		report.ByLabel = report.ByLabel[:labelLimit]
	}
	if report.ByLabel == nil {
		report.ByLabel = []labelStat{}
	}

	return report
}

// printStats renders grouped small tables in the same padded style as list.
func printStats(report statsReport) {
	fmt.Printf("Total: %d\n", report.Total)
	if report.Total > 0 {
		closed := report.ByStatus[issue.StatusClosed] + report.ByStatus[issue.StatusWontfix]
		fmt.Printf("Closed: %d (%.1f%%)\n", closed, float64(closed)*100/float64(report.Total))
	}
	fmt.Println()

	printGroup("Status", statStatuses, report.ByStatus)
	printGroup("Priority", statPriorities, report.ByPriority)

	if len(report.ByLabel) > 0 {
		fmt.Println("Labels")
		for _, stat := range report.ByLabel {
			fmt.Printf("  %s%d\n", padRight(stat.Label, 20), stat.Count)
		}
		fmt.Println()
	}

	fmt.Printf("Ready:   %d\n", report.Ready)
	fmt.Printf("Blocked: %d\n", report.Blocked)
	fmt.Printf("Deferred: %d\n", report.Deferred)
}

// printGroup prints one fixed-order count table.
func printGroup(title string, keys []string, counts map[string]int) {
	fmt.Println(title)
	for _, key := range keys {
		fmt.Printf("  %s%d\n", padRight(key, 20), counts[key])
	}
	fmt.Println()
}
