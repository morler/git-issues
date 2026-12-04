package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
		"Only title is required. Omit the ID or pass zero to allocate one. A free positive ID is kept; an existing ID is overwritten " +
		"only when the imported updated is strictly greater than the local one. An " +
		"equal date keeps the local content and is reported as a tie, because dates " +
		"only have day precision and same-day conflicts need a human. An older date " +
		"is reported as stale, and an occupied ID with different content is reported " +
		"as a conflict and skipped rather than silently overwritten. Relation " +
		"additions and removals update both sides when the target exists. If neither deferral field is set, " +
		"keep the existing deferral. Otherwise replace it; deferred=false and an empty defer-until clear it. Git is " +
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

	applyImportDeferral(incoming, existing, rec)
	if existing == nil {
		id, err := newImportID(issuesDir, incoming.ID)
		if err != nil {
			return err
		}
		incoming.ID = id
		if err := saveImportRecord(issuesDir, incoming, nil, cfg); err != nil {
			return err
		}
		summary.Created = append(summary.Created, incoming.ID)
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

	incoming.FilePath = existing.FilePath
	if err := saveImportRecord(issuesDir, incoming, existing, cfg); err != nil {
		return err
	}
	summary.Updated = append(summary.Updated, incoming.ID)
	return nil
}

// Treat the two fields as one setting. Legacy records supply neither.
func applyImportDeferral(incoming, existing *issue.Issue, rec exportRecord) {
	if rec.Deferred == nil && rec.DeferUntil == nil && existing != nil {
		incoming.Deferred = existing.Deferred
		incoming.DeferUntil = existing.DeferUntil
	}
	if rec.Deferred != nil {
		incoming.Deferred = *rec.Deferred
	}
	if rec.DeferUntil != nil {
		incoming.DeferUntil = *rec.DeferUntil
	}
}

func newImportID(issuesDir string, id int) (int, error) {
	if id == 0 {
		return issue.NextID(issuesDir)
	}
	return id, issue.EnsureIDFree(issuesDir, id)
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
		a.Created != b.Created || a.Closed != b.Closed || a.Body != b.Body ||
		a.Deferred != b.Deferred || a.DeferUntil != b.DeferUntil {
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

// saveImportRecord prepares the whole record before writing or staging any file.
func saveImportRecord(dir string, incoming, existing *issue.Issue, cfg *config.Config) error {
	var old issue.Relations
	if existing != nil {
		old = existing.Relations
	}
	added, removed := issue.DiffRelations(old, incoming.Relations)
	writes := []*issue.Issue{incoming}
	if existing == nil || len(added)+len(removed) > 0 {
		all, err := issue.LoadAll(dir)
		if err != nil {
			return err
		}
		targets, err := prepareImportRelations(all, incoming, added, removed, existing == nil)
		if err != nil {
			return err
		}
		writes = append(writes, targets...)
	}
	if err := writeImportRecord(dir, writes); err != nil {
		return err
	}
	if cfg.AutoStage {
		for _, iss := range writes {
			_ = git.Stage(dir, iss.FilePath)
		}
	}
	return nil
}

func prepareImportRelations(all []*issue.Issue, incoming *issue.Issue, added, removed []issue.RelationEntry, isNew bool) ([]*issue.Issue, error) {
	byID := make(map[int]*issue.Issue, len(all))
	for i, iss := range all {
		if iss.ID == incoming.ID {
			all[i] = incoming
		} else if byID[iss.ID] == nil {
			byID[iss.ID] = iss
		}
	}
	if isNew {
		all = append(all, incoming)
	}

	targets := syncImportTargets(byID, incoming.ID, removed, false, nil)
	targets = syncImportTargets(byID, incoming.ID, added, true, targets)
	checkCycle := isNew && hasImportOrderingReference(all, incoming.ID)
	for _, entry := range added {
		if entry.ID == incoming.ID {
			return nil, fmt.Errorf("cannot relate issue #%d to itself", incoming.ID)
		}
		checkCycle = checkCycle || entry.Relation == issue.RelationBlocks || entry.Relation == issue.RelationDependsOn
	}
	if checkCycle {
		if cycle := issue.FindCycle(all, 0, 0); cycle != nil {
			return nil, fmt.Errorf("refusing to import relation: cycle %s", issue.FormatCycle(cycle))
		}
	}
	return targets, nil
}

func syncImportTargets(byID map[int]*issue.Issue, sourceID int, entries []issue.RelationEntry, add bool, targets []*issue.Issue) []*issue.Issue {
	for _, entry := range entries {
		target := byID[entry.ID]
		if target == nil {
			continue // Missing targets remain dangling; issues check reports them.
		}
		inverse := issue.Inverse(entry.Relation)
		if containsInt(getRelSlice(target, inverse), sourceID) == add {
			continue
		}
		if add {
			issue.AddToSlice(target, inverse, sourceID)
		} else {
			issue.RemoveFromSlice(target, inverse, sourceID)
		}
		if !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
	}

	return targets
}

// A previously dangling reference can become part of a cycle when its issue is created.
func hasImportOrderingReference(all []*issue.Issue, id int) bool {
	for _, iss := range all {
		if containsInt(iss.Relations.Blocks, id) || containsInt(iss.Relations.DependsOn, id) {
			return true
		}
	}
	return false
}

func writeImportRecord(dir string, writes []*issue.Issue) error {
	originals := make([][]byte, len(writes))
	for i, iss := range writes {
		if err := issue.Validate(iss); err != nil {
			return fmt.Errorf("issue #%d: %w", iss.ID, err)
		}
		if iss.FilePath == "" {
			iss.FilePath = filepath.Join(dir, issue.Filename(iss.ID, issue.GenerateSlug(iss.Title)))
			continue
		}
		data, err := os.ReadFile(iss.FilePath)
		if err != nil {
			return err
		}
		originals[i] = data
	}
	for i, iss := range writes {
		isNew := originals[i] == nil
		if err := saveImportFile(dir, iss, isNew); err != nil {
			if isNew {
				return err // Only the first file can be new; nothing else was written.
			}
			return errors.Join(err, restoreImportFiles(writes[:i+1], originals[:i+1]))
		}
	}
	return nil
}

// Create new records exclusively so rollback never removes a pre-existing file.
func saveImportFile(dir string, iss *issue.Issue, isNew bool) error {
	if !isNew {
		return issue.SaveRaw(dir, iss)
	}
	f, err := os.OpenFile(iss.FilePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(issue.Marshal(iss))
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return errors.Join(err, os.Remove(iss.FilePath))
	}
	return nil
}

func restoreImportFiles(writes []*issue.Issue, originals [][]byte) error {
	var result error
	for i := len(writes) - 1; i >= 0; i-- {
		path := writes[i].FilePath
		var err error
		if originals[i] == nil {
			err = os.Remove(path)
			if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		} else if data, readErr := os.ReadFile(path); readErr != nil || string(data) != string(originals[i]) {
			err = os.WriteFile(path, originals[i], 0o644)
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("restoring %s: %w", path, err))
		}
	}
	return result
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
