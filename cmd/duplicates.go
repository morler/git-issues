package cmd

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/steviee/git-issues/internal/config"
	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	findDuplicatesCmd.Flags().Float64("threshold", 0.5, "Minimum Jaccard similarity (0-1)")
	findDuplicatesCmd.Flags().String("status", "", "Filter by status (open|in-progress|closed|wontfix|all; default open and in-progress)")
	findDuplicatesCmd.Flags().Int("limit", 20, "Show at most N pairs (0 for all)")
	findDuplicatesCmd.Flags().Bool("relate", false, "Write a duplicates relation for every reported pair (default off)")
	findDuplicatesCmd.Flags().String("format", "text", "Output format (text|json)")
	rootCmd.AddCommand(findDuplicatesCmd)
}

// duplicateFormats is the output set for find-duplicates. The command reports
// pairs, so there is no ids form; list serves ID-only output.
var duplicateFormats = []string{"text", "json"}

var findDuplicatesCmd = &cobra.Command{
	Use:   "find-duplicates",
	Short: "Find issues with similar titles",
	Long: "Compare issue titles with a mechanical Jaccard similarity and report pairs at or above " +
		"--threshold, highest score first. Titles are lowercased, split on non-letter non-digit " +
		"runes, short words and a small stop-word list are dropped, and CJK runs are kept whole " +
		"(there are no spaces to split on, and splitting by rune would make unrelated titles " +
		"collide). Only titles are compared: bodies are free-form Markdown whose link and " +
		"command noise swamps the word overlap. The default set is open and in-progress; " +
		"--status overrides it, including all. --relate writes a duplicates relation for every " +
		"reported pair, through issue.AddRelation so both sides stay consistent; without it the " +
		"command only reports. This is a heuristic: shared words are not the same issue, and it " +
		"never merges or closes anything. No AI and no network calls. Read-only unless --relate " +
		"is given.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		threshold, _ := cmd.Flags().GetFloat64("threshold")
		status, _ := cmd.Flags().GetString("status")
		limit, _ := cmd.Flags().GetInt("limit")
		relate, _ := cmd.Flags().GetBool("relate")
		format, _ := cmd.Flags().GetString("format")

		if !contains(duplicateFormats, format) {
			return fmt.Errorf("invalid format %q, must be one of: %s", format, strings.Join(duplicateFormats, ", "))
		}
		if threshold < 0 || threshold > 1 {
			return fmt.Errorf("invalid --threshold %g, must be between 0 and 1", threshold)
		}
		if limit < 0 {
			return fmt.Errorf("invalid --limit %d, must be >= 0", limit)
		}
		if status != "" && !contains(validStatusFilters, status) {
			return fmt.Errorf("invalid status %q, must be one of: %s", status, strings.Join(validStatusFilters, ", "))
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		cfg, err := config.Load(issuesDir)
		if err != nil {
			return err
		}

		issues, err := issue.LoadAll(issuesDir)
		if err != nil {
			return err
		}

		var eligible []*issue.Issue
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
			eligible = append(eligible, iss)
		}

		pairs := issue.FindDuplicatePairs(eligible, threshold)
		if limit > 0 && len(pairs) > limit {
			pairs = pairs[:limit]
		}

		if format == "json" {
			if pairs == nil {
				pairs = []issue.DuplicatePair{}
			}
			data, err := json.MarshalIndent(pairs, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			if relate {
				return relateDuplicatePairs(issuesDir, pairs, cfg)
			}
			return nil
		}

		if len(pairs) == 0 {
			fmt.Printf("No duplicate issues found (threshold %.2f).@@NL@@", threshold)
			return nil
		}

		byID := make(map[int]*issue.Issue, len(issues))
		for _, iss := range issues {
			byID[iss.ID] = iss
		}

		for _, pair := range pairs {
			a, ok := byID[pair.A]
			if !ok {
				continue
			}
			b, ok := byID[pair.B]
			if !ok {
				continue
			}
			fmt.Printf("%.2f  #%d %s  ~  #%d %s@@NL@@", pair.Score, a.ID, a.Title, b.ID, b.Title)
		}

		if relate {
			return relateDuplicatePairs(issuesDir, pairs, cfg)
		}
		return nil
	},
}

// relateDuplicatePairs writes a duplicates relation for every reported pair.
// AddRelation is used instead of a raw slice append so the inverse edge is
// written too, and a pair that is already related is a no-op there. A pair
// whose target disappeared between the scan and the write is skipped, because
// check reports it and aborting the batch would lose the rest.
func relateDuplicatePairs(issuesDir string, pairs []issue.DuplicatePair, cfg *config.Config) error {
	var written []string
	for _, pair := range pairs {
		if err := issue.AddRelation(issuesDir, pair.A, issue.RelationDuplicates, pair.B, cfg); err != nil {
			if strings.Contains(err.Error(), "not found") {
				continue
			}
			return err
		}
		written = append(written, fmt.Sprintf("#%d ~ #%d", pair.A, pair.B))
	}

	if len(written) == 0 {
		return nil
	}
	sort.Strings(written)
	for _, line := range written {
		fmt.Printf("Related: %s duplicates@@NL@@", line)
	}
	fmt.Println("Run issues check --fix to verify relations.")
	return nil
}
