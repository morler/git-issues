package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/steviee/git-issues/internal/config"
	"github.com/steviee/git-issues/internal/git"
	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(editCmd)
}

// errSyncRelation wraps a failure to mirror a relation change onto the target
// issue; the argument is the target ID and the underlying error.
const errSyncRelation = "failed to sync relation with #%d: %w"

var editCmd = &cobra.Command{
	Use:   "edit <id>",
	Short: "Edit an issue in $EDITOR",
	Long: "Edit a temporary Markdown draft in $EDITOR. The stored issue is saved only after the draft passes validation. " +
		"If the editor, validation, or saving fails, the error gives the path to the retained draft.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0])
		if err != nil {
			return err
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		cfg, err := config.Load(issuesDir)
		if err != nil {
			return err
		}

		iss, err := issue.LoadByID(issuesDir, id)
		if err != nil {
			return err
		}

		if err := applyIssueEdit(issuesDir, iss, cfg.AutoStage); err != nil {
			return err
		}
		fmt.Printf("Updated: #%d\n", id)
		return nil
	},
}

func applyIssueEdit(issuesDir string, original *issue.Issue, autoStage bool) error {
	name := filepath.Base(original.FilePath)
	fileID, ok := issue.IDFromFilename(name)
	if !ok {
		return fmt.Errorf("filename %q does not start with an issue ID", name)
	}
	if fileID != original.ID {
		return fmt.Errorf("filename %s does not match issue #%d", name, original.ID)
	}

	draft, err := createEditDraft(issuesDir, original.FilePath)
	if err != nil {
		return err
	}
	edited, err := readEditedDraft(draft, original.ID)
	if err != nil {
		return fmt.Errorf("%w; draft kept at %s", err, draft)
	}
	edited.FilePath = original.FilePath
	if err := issue.Save(issuesDir, edited); err != nil {
		return fmt.Errorf("%w; draft kept at %s", err, draft)
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(draft)) }()
	if autoStage {
		_ = git.Stage(issuesDir, edited.FilePath)
	}
	added, removed := issue.DiffRelations(original.Relations, edited.Relations)
	if err := syncEditedRelations(issuesDir, edited.ID, added, true, autoStage); err != nil {
		return err
	}
	return syncEditedRelations(issuesDir, edited.ID, removed, false, autoStage)
}

func createEditDraft(dir, path string) (string, error) {
	data, err := issue.ReadStoredFile(dir, path)
	if err != nil {
		return "", err
	}
	draftDir, err := os.MkdirTemp("", "issues-edit-*")
	if err != nil {
		return "", err
	}
	draft := filepath.Join(draftDir, filepath.Base(path))
	if err := os.WriteFile(draft, data, 0o600); err != nil {
		_ = os.RemoveAll(draftDir)
		return "", err
	}
	return draft, nil
}

func readEditedDraft(draft string, id int) (*issue.Issue, error) {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	cmd := exec.Command(editor, draft)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("editor failed: %w", err)
	}
	edited, err := issue.ParseFile(draft)
	if err != nil {
		return nil, fmt.Errorf("error parsing edited file: %w", err)
	}
	if edited.ID != id {
		return nil, fmt.Errorf("issue id changed from #%d to #%d; IDs are immutable", id, edited.ID)
	}
	return edited, issue.Validate(edited)
}

func syncEditedRelations(issuesDir string, id int, entries []issue.RelationEntry, add, autoStage bool) error {
	for _, entry := range entries {
		target, err := issue.LoadByID(issuesDir, entry.ID)
		if errors.Is(err, issue.ErrNotFound) {
			continue // dangling reference; check reports it
		}
		if err != nil {
			return fmt.Errorf(errSyncRelation, entry.ID, err)
		}
		if add {
			issue.AddToSlice(target, issue.Inverse(entry.Relation), id)
		} else {
			issue.RemoveFromSlice(target, issue.Inverse(entry.Relation), id)
		}
		if err := issue.Save(issuesDir, target); err != nil {
			return fmt.Errorf(errSyncRelation, entry.ID, err)
		}
		if autoStage {
			_ = git.Stage(issuesDir, target.FilePath)
		}
	}
	return nil
}
