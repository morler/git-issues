package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/steviee/git-issues/internal/config"
	"github.com/steviee/git-issues/internal/git"
	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	importCmd.Flags().StringP("file", "f", ".issues/import.jsonl", "Read JSONL from this file (- for stdin)")
	rootCmd.AddCommand(importCmd)
}

// importSummary is the report printed after an import. Each skip bucket names
// its cause, so a caller can tell "the file is older" from "two branches
// disagreed on the same day", which are different problems to fix.
type importSummary struct {
	Created      []int
	Updated      []int
	StaleSkipped []int
	TieKeptLocal []int
	Conflicts    []int
	Errors       []string
}

var importCmd = &cobra.Command{
	Use:   "import",
	Short: "Import issues from JSONL",
	Long: "Read one JSON object per line as written by issues export and upsert by ID. " +
		"Only title is required. A new ID is created; an existing ID is overwritten " +
		"only when the imported updated is strictly greater than the local one. An " +
		"equal date keeps the local content and is reported as a tie, because dates " +
		"only have day precision and same-day conflicts need a human. An older date " +
		"is reported as stale, and an occupied ID with different content is reported " +
		"as a conflict and skipped rather than silently overwritten. Relation " +
		"changes go through issue.AddRelation so both sides stay consistent. Git is " +
		"the backup: export exists for interop and migration, not for restore. " +
		"Run issues check --fix afterwards.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		cfg, err := config.Load(issuesDir)
		if err != nil {
			return err
		}

		path, _ := cmd.Flags().GetString("file")

		var f *os.File
		if path == "-" {
			if stdinIsTerminal() {
				return fmt.Errorf("import from stdin requires piped input; pass --file instead")
			}
			f = os.Stdin
		} else {
			var openErr error
			f, openErr = os.Open(path)
			if openErr != nil {
				return fmt.Errorf("reading import file: %w", openErr)
			}
			defer func() { _ = f.Close() }()
		}

		summary := &importSummary{}
		scanner := bufio.NewScanner(f)
		// Issue bodies are free-form Markdown and can exceed the 64 KiB default.
		scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

		for lineNo := 1; scanner.Scan(); lineNo++ {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}

			var rec exportRecord
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				summary.Errors = append(summary.Errors, fmt.Sprintf("line %d: invalid JSON: %v", lineNo, err))
				continue
			}

			if err := importRecord(issuesDir, rec, cfg, summary); err != nil {
				summary.Errors = append(summary.Errors, fmt.Sprintf("line %d: %v", lineNo, err))
			}
		}
		if err := scanner.Err(); err != nil {
			return fmt.Errorf("reading import file: %w", err)
		}

		printImportSummary(summary)
		if len(summary.Errors) > 0 {
			return fmt.Errorf("%d import errors", len(summary.Errors))
		}
		return nil
	},
}

// importRecord applies one JSONL line. Per-line failures are returned so the
// caller can report the line number and keep going; they are never fatal to
// the whole file.
func importRecord(issuesDir string, rec exportRecord, cfg *config.Config, summary *importSummary) error {
	if strings.TrimSpace(rec.Title) == "" {
		return fmt.Errorf("title must not be empty")
	}
	if rec.ID < 0 {
		return fmt.Errorf("invalid issue ID: %d", rec.ID)
	}

	// Only title is required. Fill the rest the way new does, so a hand-
	// written {"title":"..."} line imports; otherwise Validate would reject it
	// for an empty created date that the caller never had to supply.
	if rec.Status == "" {
		rec.Status = issue.StatusOpen
	}
	if rec.Priority == "" {
		rec.Priority = cfg.DefaultPriority
	}
	if rec.Created == "" {
		rec.Created = issue.Today()
	}
	if rec.Updated == "" {
		rec.Updated = rec.Created
	}
	if rec.Labels == nil {
		rec.Labels = []string{}
	}

	incoming := &issue.Issue{
		ID:        rec.ID,
		Title:     rec.Title,
		Status:    rec.Status,
		Priority:  rec.Priority,
		Labels:    rec.Labels,
		Relations: rec.Relations,
		Created:   rec.Created,
		Updated:   rec.Updated,
		Closed:    rec.Closed,
		Body:      rec.Body,
	}

	var existing *issue.Issue
	if rec.ID != 0 {
		local, err := issue.LoadByID(issuesDir, rec.ID)
		switch {
		case err == nil:
			existing = local
		case errors.Is(err, issue.ErrNotFound):
			// New ID.
		default:
			return err
		}
	}

	if existing == nil {
		nextID, err := issue.NextID(issuesDir)
		if err != nil {
			return err
		}
		// A record with no ID is new, so the ID must exist before validation:
		// Validate rejects id <= 0, and that check is what keeps a bad record
		// from ever reaching disk.
		incoming.ID = nextID
		if err := issue.Validate(incoming); err != nil {
			return err
		}
		if err := issue.SaveRaw(issuesDir, incoming); err != nil {
			return err
		}
		summary.Created = append(summary.Created, incoming.ID)
		if err := syncImportRelations(issuesDir, incoming, cfg); err != nil {
			return err
		}
		return nil
	}

	// Existing ID: the date decides, and only a strictly newer record wins.
	switch {
	case rec.Updated < existing.Updated:
		summary.StaleSkipped = append(summary.StaleSkipped, existing.ID)
		return nil
	case rec.Updated == existing.Updated:
		if sameIssueContent(incoming, existing) {
			// An identical round-trip is a no-op, not a conflict.
			return nil
		}
		summary.TieKeptLocal = append(summary.TieKeptLocal, existing.ID)
		return nil
	}

	// Strictly newer, but an occupied ID with unrelated content is a merge
	// conflict between branches, not an update; overwriting silently would
	// destroy the local issue.
	if !compatibleIssue(incoming, existing) {
		summary.Conflicts = append(summary.Conflicts, existing.ID)
		return nil
	}

	if err := issue.Validate(incoming); err != nil {
		return err
	}
	incoming.FilePath = existing.FilePath
	if err := issue.SaveRaw(issuesDir, incoming); err != nil {
		return err
	}
	if err := syncImportRelations(issuesDir, incoming, cfg); err != nil {
		return err
	}
	summary.Updated = append(summary.Updated, incoming.ID)
	return nil
}

// compatibleIssue reports whether the imported record describes the same
// issue as the local file. A differing title means two branches minted the
// same ID for unrelated work; everything else is a normal field update.
func compatibleIssue(incoming, existing *issue.Issue) bool {
	return strings.TrimSpace(incoming.Title) == strings.TrimSpace(existing.Title)
}

// sameIssueContent compares the fields that export round-trips, so an
// unchanged record is a no-op rather than a spurious tie.
func sameIssueContent(a, b *issue.Issue) bool {
	if a.Title != b.Title || a.Status != b.Status || a.Priority != b.Priority ||
		a.Created != b.Created || a.Closed != b.Closed || a.Body != b.Body {
		return false
	}
	if strings.Join(a.Labels, "\x00") != strings.Join(b.Labels, "\x00") {
		return false
	}
	return sameInts(a.Relations.Blocks, b.Relations.Blocks) &&
		sameInts(a.Relations.DependsOn, b.Relations.DependsOn) &&
		sameInts(a.Relations.RelatedTo, b.Relations.RelatedTo) &&
		sameInts(a.Relations.Duplicates, b.Relations.Duplicates)
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// syncImportRelations makes the imported relations bidirectional. The source
// side was written by SaveRaw, so only the inverse edge on each target needs
// adding; AddRelation would rewrite the source too.
func syncImportRelations(issuesDir string, incoming *issue.Issue, cfg *config.Config) error {
	for _, rel := range []struct {
		name string
		ids  []int
	}{
		{issue.RelationBlocks, incoming.Relations.Blocks},
		{issue.RelationDependsOn, incoming.Relations.DependsOn},
		{issue.RelationRelatedTo, incoming.Relations.RelatedTo},
	} {
		for _, targetID := range rel.ids {
			target, err := issue.LoadByID(issuesDir, targetID)
			if err != nil {
				if errors.Is(err, issue.ErrNotFound) {
					continue // dangling reference; issues check reports it
				}
				return err
			}
			issue.AddToSlice(target, issue.Inverse(rel.name), incoming.ID)
			if err := issue.SaveRaw(issuesDir, target); err != nil {
				return err
			}
			if cfg.AutoStage {
				_ = git.Stage(issuesDir, target.FilePath)
			}
		}
	}

	if cfg.AutoStage {
		_ = git.Stage(issuesDir, incoming.FilePath)
	}
	return nil
}

func printImportSummary(s *importSummary) {
	if len(s.Created) > 0 {
		fmt.Printf("Created %d: %s\n", len(s.Created), formatIDs(s.Created))
	}
	if len(s.Updated) > 0 {
		fmt.Printf("Updated %d: %s\n", len(s.Updated), formatIDs(s.Updated))
	}
	if len(s.StaleSkipped) > 0 {
		fmt.Printf("Skipped %d stale: %s\n", len(s.StaleSkipped), formatIDs(s.StaleSkipped))
	}
	if len(s.TieKeptLocal) > 0 {
		fmt.Printf("Kept %d local (same updated date): %s\n", len(s.TieKeptLocal), formatIDs(s.TieKeptLocal))
	}
	if len(s.Conflicts) > 0 {
		fmt.Printf("Conflicts %d: %s\n", len(s.Conflicts), formatIDs(s.Conflicts))
	}

	// Each bad line names its line number; printing only the final count would
	// make "1 import errors" impossible to act on.
	for _, msg := range s.Errors {
		fmt.Fprintf(os.Stderr, "Error: %s\n", msg)
	}

	total := len(s.Created) + len(s.Updated) + len(s.StaleSkipped) + len(s.TieKeptLocal) + len(s.Conflicts)
	if total == 0 && len(s.Errors) == 0 {
		fmt.Println("Nothing imported.")
		return
	}
	if len(s.Created)+len(s.Updated) > 0 {
		fmt.Println("Run issues check --fix to verify relations.")
	}
}

func formatIDs(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("#%d", id)
	}
	return strings.Join(parts, " ")
}
