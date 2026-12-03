package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	historyCmd.Flags().Bool("patch", false, "Show the full diff of each commit")
	historyCmd.Flags().Int("limit", 0, "Show at most N commits (0 for no limit)")
	historyCmd.Flags().String("format", "text", "Output format (text|json)")
	rootCmd.AddCommand(historyCmd)
}

// historyFormats is the output set for history. --patch and --format json are
// mutually exclusive, so text is the only format that can carry a diff.
var historyFormats = []string{"text", "json"}

// historyCommit is one commit in the --format json payload.
type historyCommit struct {
	SHA     string `json:"sha"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

var historyCmd = &cobra.Command{
	Use:   "history <id>",
	Short: "Show the commit history of one issue",
	Long:  "Wraps git log --follow for one issue file. Issue files are Markdown under .issues/ and the filename keeps its ID for life, so --follow gives the complete change history, including renames. Read-only; no files are modified or staged.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0])
		if err != nil {
			return err
		}

		patch, _ := cmd.Flags().GetBool("patch")
		limit, _ := cmd.Flags().GetInt("limit")
		format, _ := cmd.Flags().GetString("format")

		if !contains(historyFormats, format) {
			return fmt.Errorf("invalid format %q, must be one of: %s", format, strings.Join(historyFormats, ", "))
		}
		if limit < 0 {
			return fmt.Errorf("invalid --limit %d, must be >= 0", limit)
		}
		if patch && format == "json" {
			// A diff has no place in the fixed {sha,date,subject} fields, and
			// dropping it silently would make --patch look broken.
			return fmt.Errorf("--patch and --format json are mutually exclusive")
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		repoRoot, err := gitRepoRoot(issuesDir)
		if err != nil {
			return err
		}

		relPath, err := issueRelPath(repoRoot, issuesDir, id)
		if err != nil {
			return err
		}

		output, err := gitLogForPath(repoRoot, relPath, patch, limit)
		if err != nil {
			return err
		}

		commits := parseHistoryCommits(output)
		if format == "json" {
			if commits == nil {
				commits = []historyCommit{}
			}
			data, err := json.MarshalIndent(commits, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}

		if len(commits) == 0 {
			fmt.Printf("No history for #%d (file is not committed yet).\n", id)
			return nil
		}

		if patch {
			// git already formatted the diff; printing it verbatim keeps the
			// hunk headers and line endings exactly as git produced them.
			fmt.Print(output)
			return nil
		}

		for _, commit := range commits {
			fmt.Printf("%s %s %s\n", commit.SHA, commit.Date, commit.Subject)
		}
		return nil
	},
}

// gitRepoRoot returns the absolute worktree root of the repository that
// contains issuesDir.
func gitRepoRoot(issuesDir string) (string, error) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	gitCmd := exec.Command("git", "-C", issuesDir, "rev-parse", "--show-toplevel")
	gitCmd.Stdout = &stdout
	gitCmd.Stderr = &stderr
	if err := gitCmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("not inside a git repository: %s", msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// gitHasCommits reports whether the repository has at least one commit. An
// unborn branch makes git log fail with "your current branch ... has no
// commits yet"; that is a brand-new repo, not a broken history, so callers
// treat it as an empty result.
func gitHasCommits(repoRoot string) bool {
	gitCmd := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", "HEAD")
	return gitCmd.Run() == nil
}

// issueRelPath resolves the issue file relative to the repository root. A
// deleted issue still has history, so when LoadByID reports ErrNotFound the
// path is recovered from the filenames git recorded instead of failing.
func issueRelPath(repoRoot, issuesDir string, id int) (string, error) {
	iss, err := issue.LoadByID(issuesDir, id)
	if err == nil {
		rel, relErr := filepath.Rel(repoRoot, iss.FilePath)
		if relErr != nil {
			return "", fmt.Errorf("resolving #%d path: %w", id, relErr)
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("issue #%d is outside the repository root", id)
		}
		return filepath.ToSlash(rel), nil
	}
	if !errors.Is(err, issue.ErrNotFound) {
		return "", err
	}

	// The file is gone from disk. The ID is stable in the filename, so ask git
	// which paths by that ID ever appeared.
	paths, gitErr := gitRecordedPaths(repoRoot, id)
	if gitErr != nil {
		return "", gitErr
	}
	if len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// gitRecordedPaths lists every path under .issues/ whose filename carries the
// issue ID, across all commits that touched or deleted it.
func gitRecordedPaths(repoRoot string, id int) ([]string, error) {
	if !gitHasCommits(repoRoot) {
		return nil, nil
	}

	pattern := fmt.Sprintf(":(glob).issues/%04d-*.md", id)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	gitCmd := exec.Command("git", "-C", repoRoot, "log", "--all", "--format=", "--name-only", "--", pattern)
	gitCmd.Stdout = &stdout
	gitCmd.Stderr = &stderr
	if err := gitCmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git log failed: %s", msg)
	}

	seen := make(map[string]bool)
	var paths []string
	for _, line := range strings.Split(stdout.String(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		paths = append(paths, line)
	}
	sort.Strings(paths)
	return paths, nil
}

// gitLogForPath runs the actual history query. Limit is passed to git rather
// than applied to the parsed slice, so --patch cannot truncate a diff.
func gitLogForPath(repoRoot, relPath string, patch bool, limit int) (string, error) {
	if !gitHasCommits(repoRoot) {
		return "", nil
	}

	args := []string{"-C", repoRoot, "log", "--follow", "--date=short", "--format=%h%x09%ad%x09%s"}
	if patch {
		args = append(args, "-p")
	}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	args = append(args, "--", relPath)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	gitCmd := exec.Command("git", args...)
	gitCmd.Stdout = &stdout
	gitCmd.Stderr = &stderr
	if err := gitCmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git log failed: %s", msg)
	}
	return stdout.String(), nil
}

// parseHistoryCommits keeps only the header lines git log emits. Diffs from
// --patch and blank lines are skipped, so the JSON payload stays fixed.
func parseHistoryCommits(output string) []historyCommit {
	var commits []historyCommit
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "@@") {
			continue
		}
		fields := strings.SplitN(line, "	", 3)
		if len(fields) < 3 {
			continue
		}
		commits = append(commits, historyCommit{SHA: fields[0], Date: fields[1], Subject: fields[2]})
	}
	return commits
}
