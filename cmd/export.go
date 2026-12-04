package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	exportCmd.Flags().StringP("output", "o", "", "Write to this file instead of stdout")
	exportCmd.Flags().String("status", "all", "Filter by status (open|in-progress|closed|wontfix|all)")
	exportCmd.Flags().String("priority", "", "Filter by priority (low|medium|high|critical)")
	exportCmd.Flags().StringSlice("label", nil, "Filter by label (OR logic)")
	exportCmd.Flags().StringSlice("label-all", nil, "Filter by labels (AND logic)")
	exportCmd.Flags().String("label-pattern", "", "Filter by label glob")
	exportCmd.Flags().String("title-contains", "", "Filter by title substring (case-insensitive)")
	exportCmd.Flags().Int("limit", 0, "Export at most N issues after sorting (0 for no limit)")
	exportCmd.Flags().String("sort", "priority", "Sort by (priority|id|updated|created)")
	exportCmd.Flags().String("format", "json", "Output format (json)")
	rootCmd.AddCommand(exportCmd)
}

// exportRecord is the JSONL line for one issue. It is separate from
// issue.Issue on purpose: Issue.Body is json:"-", so reusing its tags would
// silently drop the body and leave the export useless for interop or
// migration. These field names are the wire contract for import.
type exportRecord struct {
	ID         int             `json:"id"`
	Title      string          `json:"title"`
	Status     string          `json:"status"`
	Priority   string          `json:"priority"`
	Labels     []string        `json:"labels"`
	Relations  issue.Relations `json:"relations"`
	Created    string          `json:"created"`
	Updated    string          `json:"updated"`
	Closed     string          `json:"closed,omitempty"`
	Deferred   *bool           `json:"deferred,omitempty"`
	DeferUntil *string         `json:"defer-until,omitempty"`
	Body       string          `json:"body"`
}

var exportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export issues as JSONL",
	Long: "Write one JSON object per line, including the body and deferral settings. Deferred issues are included unless excluded by a filter. This is not a backup " +
		"scheme: git is. export exists for interop and migration, and its output is " +
		"the input format for issues import. Read-only; no files are modified or " +
		"staged.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		format, _ := cmd.Flags().GetString("format")
		if format != "json" {
			return fmt.Errorf("invalid format %q, must be one of: json", format)
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		opts := filterOptionsFromFlags(cmd)
		opts.includeDeferred = true
		sortBy, _ := cmd.Flags().GetString("sort")
		if err := validateListFlags(opts, sortBy, "json"); err != nil {
			return err
		}

		issues, err := issue.LoadAll(issuesDir)
		if err != nil {
			return err
		}

		filtered := filterIssues(issues, opts)
		sortIssues(filtered, sortBy)
		filtered = applyLimit(filtered, opts.limit)

		var buf strings.Builder
		for _, iss := range filtered {
			data, err := json.Marshal(toExportRecord(iss))
			if err != nil {
				return err
			}
			buf.Write(data)
			buf.WriteByte('\n')
		}

		output, _ := cmd.Flags().GetString("output")
		if output == "" {
			fmt.Print(buf.String())
			return nil
		}

		if err := os.WriteFile(output, []byte(buf.String()), 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", output, err)
		}
		fmt.Printf("Exported %d issues to %s\n", len(filtered), output)
		return nil
	},
}

// toExportRecord copies an issue into the wire format. Labels and the four
// relation slices are normalised to empty slices, so a record never carries
// null where import expects a list.
func toExportRecord(iss *issue.Issue) exportRecord {
	return exportRecord{
		ID:       iss.ID,
		Title:    iss.Title,
		Status:   iss.Status,
		Priority: iss.Priority,
		Labels:   append([]string{}, iss.Labels...),
		Relations: issue.Relations{
			Blocks:     append([]int{}, iss.Relations.Blocks...),
			DependsOn:  append([]int{}, iss.Relations.DependsOn...),
			RelatedTo:  append([]int{}, iss.Relations.RelatedTo...),
			Duplicates: append([]int{}, iss.Relations.Duplicates...),
		},
		Created:    iss.Created,
		Updated:    iss.Updated,
		Closed:     iss.Closed,
		Deferred:   new(iss.Deferred),
		DeferUntil: new(iss.DeferUntil),
		Body:       iss.Body,
	}
}
