package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	listCmd.Flags().String("status", "open", "Filter by status (open|in-progress|closed|wontfix|all)")
	listCmd.Flags().String("priority", "", "Filter by priority (low|medium|high|critical)")
	listCmd.Flags().StringSlice("label", nil, "Filter by label (OR logic, repeatable)")
	listCmd.Flags().Int("blocks", 0, "Filter issues that block this ID")
	listCmd.Flags().Int("depends-on", 0, "Filter issues that depend on this ID")
	listCmd.Flags().Int("limit", 0, "Show at most N issues after sorting (0 for no limit)")
	listCmd.Flags().Bool("include-deferred", false, "Include deferred issues in the result")
	listCmd.Flags().StringSlice("label-all", nil, "Filter by labels (AND logic, repeatable)")
	listCmd.Flags().String("label-pattern", "", "Filter by label glob (e.g. tech-*)")
	listCmd.Flags().String("title-contains", "", "Filter by title substring (case-insensitive)")
	listCmd.Flags().String("sort", "priority", "Sort by (priority|id|updated|created)")
	listCmd.Flags().String("format", "table", "Output format (table|json|ids)")
	rootCmd.AddCommand(listCmd)
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List issues",
	RunE: func(cmd *cobra.Command, args []string) error {
		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		opts := filterOptionsFromFlags(cmd)
		sortBy, _ := cmd.Flags().GetString("sort")
		format, _ := cmd.Flags().GetString("format")

		if err := validateListFlags(opts, sortBy, format); err != nil {
			return err
		}

		issues, err := issue.LoadAll(issuesDir)
		if err != nil {
			return err
		}

		// Build ID->Issue lookup for relation checks
		issueMap := make(map[int]*issue.Issue)
		for _, iss := range issues {
			issueMap[iss.ID] = iss
		}

		// Filter
		filtered := filterIssues(issues, opts)

		// Sort
		sortIssues(filtered, sortBy)
		filtered = applyLimit(filtered, opts.limit)

		// Output
		switch format {
		case "json":
			data, err := json.MarshalIndent(filtered, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
		case "ids":
			ids := make([]string, len(filtered))
			for i, iss := range filtered {
				ids[i] = fmt.Sprintf("%d", iss.ID)
			}
			fmt.Println(strings.Join(ids, " "))
		default:
			printTable(filtered, issueMap, opts)
		}

		return nil
	},
}

// filterOptions collects the `issues list` filter flags.
type filterOptions struct {
	status          string
	priority        string
	labels          []string
	labelsAll       []string
	labelPattern    string
	titleContains   string
	blocksID        int
	dependsOnID     int
	limit           int
	includeDeferred bool
}

var validSorts = []string{"priority", "id", "updated", "created"}
var validFormats = []string{"table", "json", "ids"}

// validStatusFilters is ValidStatuses plus the "all" escape hatch.
var validStatusFilters = append(append([]string{}, issue.ValidStatuses...), "all")

// validateListFlags rejects unknown flag values before any issue is loaded, so
// a typo fails loudly instead of looking like "no issues match".
func validateListFlags(opts filterOptions, sortBy, format string) error {
	if !contains(validStatusFilters, opts.status) {
		return fmt.Errorf("invalid status %q, must be one of: %s", opts.status, strings.Join(validStatusFilters, ", "))
	}
	if opts.priority != "" && !contains(issue.ValidPriorities, opts.priority) {
		return fmt.Errorf("invalid priority %q, must be one of: %s", opts.priority, strings.Join(issue.ValidPriorities, ", "))
	}
	if !contains(validSorts, sortBy) {
		return fmt.Errorf("invalid sort %q, must be one of: %s", sortBy, strings.Join(validSorts, ", "))
	}
	if !contains(validFormats, format) {
		return fmt.Errorf("invalid format %q, must be one of: %s", format, strings.Join(validFormats, ", "))
	}
	if opts.limit < 0 {
		return fmt.Errorf("invalid --limit %d, must be >= 0", opts.limit)
	}
	if opts.labelPattern != "" {
		if _, err := path.Match(opts.labelPattern, ""); err != nil {
			return fmt.Errorf("invalid --label-pattern %q: %v", opts.labelPattern, err)
		}
	}
	return nil
}

// filterOptionsFromFlags reads the list filters from the command flags.
func filterOptionsFromFlags(cmd *cobra.Command) filterOptions {
	var opts filterOptions
	opts.status, _ = cmd.Flags().GetString("status")
	opts.priority, _ = cmd.Flags().GetString("priority")
	opts.labels, _ = cmd.Flags().GetStringSlice("label")
	opts.labelsAll, _ = cmd.Flags().GetStringSlice("label-all")
	opts.labelPattern, _ = cmd.Flags().GetString("label-pattern")
	opts.titleContains, _ = cmd.Flags().GetString("title-contains")
	opts.limit, _ = cmd.Flags().GetInt("limit")
	opts.includeDeferred, _ = cmd.Flags().GetBool("include-deferred")
	opts.blocksID, _ = cmd.Flags().GetInt("blocks")
	opts.dependsOnID, _ = cmd.Flags().GetInt("depends-on")
	return opts
}

func filterIssues(issues []*issue.Issue, opts filterOptions) []*issue.Issue {
	// Start non-nil so an empty result marshals as [] instead of null.
	filtered := make([]*issue.Issue, 0, len(issues))
	for _, iss := range issues {
		if matchesFilters(iss, opts) {
			filtered = append(filtered, iss)
		}
	}
	return filtered
}

// matchesFilters reports whether an issue satisfies every active filter.
func matchesFilters(iss *issue.Issue, opts filterOptions) bool {
	// deferred is not blocked: it is hidden until its own read-time wake-up,
	// so it drops out of every view unless --include-deferred asks for it.
	if !opts.includeDeferred && issue.DeferredOn(iss, time.Now()) {
		return false
	}
	if opts.status != "all" && iss.Status != opts.status {
		return false
	}
	if opts.priority != "" && iss.Priority != opts.priority {
		return false
	}
	if len(opts.labels) > 0 && !hasAnyLabel(iss.Labels, opts.labels) {
		return false
	}
	if len(opts.labelsAll) > 0 && !hasAllLabels(iss.Labels, opts.labelsAll) {
		return false
	}
	if opts.labelPattern != "" && !hasLabelMatching(iss.Labels, opts.labelPattern) {
		return false
	}
	if opts.titleContains != "" && !strings.Contains(strings.ToLower(iss.Title), strings.ToLower(opts.titleContains)) {
		return false
	}
	if opts.blocksID != 0 && !containsInt(iss.Relations.Blocks, opts.blocksID) {
		return false
	}
	if opts.dependsOnID != 0 && !containsInt(iss.Relations.DependsOn, opts.dependsOnID) {
		return false
	}
	return true
}

func hasAnyLabel(issueLabels, filterLabels []string) bool {
	for _, fl := range filterLabels {
		for _, il := range issueLabels {
			if il == fl {
				return true
			}
		}
	}
	return false
}

func hasAllLabels(issueLabels, filterLabels []string) bool {
	for _, fl := range filterLabels {
		found := false
		for _, il := range issueLabels {
			if il == fl {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// hasLabelMatching reports whether any label matches the glob. An invalid
// pattern is rejected by validateListFlags before this runs.
func hasLabelMatching(issueLabels []string, pattern string) bool {
	for _, il := range issueLabels {
		if ok, err := path.Match(pattern, il); err == nil && ok {
			return true
		}
	}
	return false
}

// applyLimit truncates an already-sorted slice. Sorting first keeps the cut
// deterministic instead of depending on directory order.
func applyLimit(issues []*issue.Issue, limit int) []*issue.Issue {
	if limit <= 0 || len(issues) <= limit {
		return issues
	}
	return issues[:limit]
}

func containsInt(slice []int, val int) bool {
	for _, v := range slice {
		if v == val {
			return true
		}
	}
	return false
}

func sortIssues(issues []*issue.Issue, sortBy string) {
	sort.SliceStable(issues, func(i, j int) bool {
		switch sortBy {
		case "id":
			return issues[i].ID < issues[j].ID
		case "updated":
			return issues[i].Updated > issues[j].Updated
		case "created":
			return issues[i].Created > issues[j].Created
		default: // priority
			ri := issue.PriorityRank(issues[i].Priority)
			rj := issue.PriorityRank(issues[j].Priority)
			if ri != rj {
				return ri > rj
			}
			return issues[i].ID < issues[j].ID
		}
	})
}

// emptyListMessage names the active filters so an empty table is not mistaken
// for an empty database.
func emptyListMessage(opts filterOptions) string {
	if opts.priority != "" || len(opts.labels) > 0 || len(opts.labelsAll) > 0 ||
		opts.labelPattern != "" || opts.titleContains != "" ||
		opts.blocksID != 0 || opts.dependsOnID != 0 {
		return "No matching issues found."
	}
	if opts.status == "all" {
		return "No issues found."
	}
	return fmt.Sprintf("No %s issues found.", opts.status)
}

// Table column widths, in display cells. titleWidth and labelWidth leave room
// for the padding that separates the column from the next one.
const (
	idWidth     = 6
	priWidth    = 10
	statusWidth = 13
	titleWidth  = 44
	labelWidth  = 20
)

func printTable(issues []*issue.Issue, issueMap map[int]*issue.Issue, opts filterOptions) {
	if len(issues) == 0 {
		fmt.Println(emptyListMessage(opts))
		return
	}

	hasSymbols := false

	_, _ = fmt.Fprintf(os.Stdout, "%s%s%s%s%s%s\n",
		padRight("ID", idWidth),
		padRight("PRI", priWidth),
		padRight("STATUS", statusWidth),
		padRight("TITLE", titleWidth+2),
		padRight("LABELS", labelWidth+2),
		"")

	for _, iss := range issues {
		relStr, hasMarker := relationMarker(iss, issueMap)
		hasSymbols = hasSymbols || hasMarker

		_, _ = fmt.Fprintf(os.Stdout, "%s%s%s%s%s%s\n",
			padRight(fmt.Sprintf("%04d", iss.ID), idWidth),
			padRight(iss.Priority, priWidth),
			padRight(iss.Status, statusWidth),
			padRight(truncateDisplay(iss.Title, titleWidth), titleWidth+2),
			padRight(truncateDisplay(formatLabels(iss.Labels), labelWidth), labelWidth+2),
			relStr)
	}

	if hasSymbols {
		fmt.Println()
		fmt.Println("⬛ = blocks open issues   ⬜ = blocked by open issue")
	}
}

// formatLabels renders the label column, or an empty string when the issue has
// no labels.
func formatLabels(labels []string) string {
	if len(labels) == 0 {
		return ""
	}
	return "[" + strings.Join(labels, ", ") + "]"
}

// relationMarker renders the ⬛/⬜ relation column and reports whether any
// marker was printed. Only relations to still-open issues count, so a closed
// blocker disappears from the table.
func relationMarker(iss *issue.Issue, issueMap map[int]*issue.Issue) (string, bool) {
	parts := make([]string, 0, 2)
	if ids := openIDs(iss.Relations.Blocks, issueMap); len(ids) > 0 {
		parts = append(parts, "⬛ "+formatIDList(ids))
	}
	if ids := openIDs(iss.Relations.DependsOn, issueMap); len(ids) > 0 {
		parts = append(parts, "⬜ "+formatIDList(ids))
	}
	return strings.Join(parts, "  "), len(parts) > 0
}

// openIDs filters ids down to the issues that are still open or in progress.
func openIDs(ids []int, issueMap map[int]*issue.Issue) []int {
	var open []int
	for _, id := range ids {
		related, ok := issueMap[id]
		if ok && (related.Status == issue.StatusOpen || related.Status == issue.StatusInProgress) {
			open = append(open, id)
		}
	}
	return open
}

func formatIDList(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("%d", id)
	}
	return strings.Join(parts, ",")
}
