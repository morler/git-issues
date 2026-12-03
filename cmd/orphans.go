package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	orphansCmd.Flags().String("format", "text", "Output format (text|json)")
	rootCmd.AddCommand(orphansCmd)
}

// orphanRefPattern matches only explicit references such as "ref #12",
// "closes 12" or "fixes #7". A bare #N is deliberately not a reference: it is
// too easy to write an incidental number in prose and get a false positive.
var orphanRefPattern = regexp.MustCompile(`(?i)\b(?:refs?|closes?|fixes?|resolves?):?\s*#?(\d+)\b`)

// commitRecord is one commit from git log, parsed from a single invocation.
type commitRecord struct {
	SHA     string
	Date    string
	Subject string
	Body    string
}

// orphanCommit is one commit that referenced an issue, as reported in JSON.
type orphanCommit struct {
	SHA     string `json:"sha"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

// orphanIssue is one still-open issue mentioned by at least one commit.
type orphanIssue struct {
	ID      int            `json:"id"`
	Title   string         `json:"title"`
	Status  string         `json:"status"`
	Commits []orphanCommit `json:"commits"`
}

var orphansCmd = &cobra.Command{
	Use:   "orphans",
	Short: "List open issues referenced by commits",
	Long: "List open or in-progress issues that commits say they reference, " +
		"which usually means the work landed but the issue was never closed. " +
		"Only explicit references are counted: ref, refs, close, closes, fix, " +
		"fixes, resolve, resolves, optionally followed by #, in a commit subject " +
		"or body. A bare #N is not a reference. This is a heuristic: an ID may " +
		"point at another project. Read-only; close issues with issues done.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		format, _ := cmd.Flags().GetString("format")
		if !contains([]string{"text", "json"}, format) {
			return fmt.Errorf("invalid format %q, must be one of: text, json", format)
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		commits, err := loadOrphanCommits()
		if err != nil {
			return err
		}

		issues, err := issue.LoadAll(issuesDir)
		if err != nil {
			return err
		}

		open := make(map[int]*issue.Issue, len(issues))
		for _, iss := range issues {
			if iss.Status == issue.StatusOpen || iss.Status == issue.StatusInProgress {
				open[iss.ID] = iss
			}
		}

		orphans := collectOrphans(commits, open)

		if format == "json" {
			if orphans == nil {
				orphans = []orphanIssue{}
			}
			data, err := json.MarshalIndent(orphans, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}

		if len(orphans) == 0 {
			fmt.Println("No orphaned issues.")
			return nil
		}

		for _, orphan := range orphans {
			for i, commit := range orphan.Commits {
				if i == 0 {
					fmt.Printf("#%d %s [%s] ← %s %s %s\n",
						orphan.ID, orphan.Title, orphan.Status,
						shortSHA(commit.SHA), commit.Date, commit.Subject)
					continue
				}
				fmt.Printf("    ↑ %s %s %s\n", shortSHA(commit.SHA), commit.Date, commit.Subject)
			}
		}
		return nil
	},
}

// loadOrphanCommits runs git log once and parses the unit-separated records.
// Unit separators (0x1f) and record separators (0x1e) cannot appear in a
// commit message, so no escaping is needed. --no-merges keeps merge commits,
// whose message is usually just "Merge branch ...", out of the scan.
func loadOrphanCommits() ([]commitRecord, error) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	gitCmd := exec.Command("git", "log", "--no-merges", "--date=short",
		"--format=%H%x1f%ad%x1f%s%x1f%b%x1e")
	gitCmd.Stdout = &stdout
	gitCmd.Stderr = &stderr
	if err := gitCmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git log failed (not a git repository?): %s", msg)
	}

	return parseCommitRecords(stdout.String()), nil
}

// parseCommitRecords splits git log output into records. Empty records are
// dropped so a trailing record separator does not produce a blank commit.
func parseCommitRecords(output string) []commitRecord {
	var records []commitRecord
	for _, raw := range strings.Split(output, "\x1e") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		fields := strings.SplitN(raw, "\x1f", 4)
		if len(fields) < 4 {
			// Defensive: a malformed record must not abort the whole scan.
			continue
		}
		records = append(records, commitRecord{
			SHA:     fields[0],
			Date:    fields[1],
			Subject: fields[2],
			Body:    fields[3],
		})
	}
	return records
}

// referencedIDs returns the explicit issue references in a commit, scanning
// the subject and the body. Duplicates within one commit collapse.
func referencedIDs(commit commitRecord) []int {
	seen := make(map[int]bool)
	var ids []int
	for _, text := range []string{commit.Subject, commit.Body} {
		for _, match := range orphanRefPattern.FindAllStringSubmatch(text, -1) {
			id, err := strconv.Atoi(match[1])
			if err != nil || id <= 0 || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

// collectOrphans joins commits with the still-open issue set. Each issue is
// reported once with every commit that references it, oldest first, so the
// first entry is the earliest reference and the last is the newest.
func collectOrphans(commits []commitRecord, open map[int]*issue.Issue) []orphanIssue {
	byID := make(map[int]*orphanIssue)
	for _, commit := range commits {
		for _, id := range referencedIDs(commit) {
			iss, ok := open[id]
			if !ok {
				continue
			}
			orphan, ok := byID[id]
			if !ok {
				orphan = &orphanIssue{ID: iss.ID, Title: iss.Title, Status: iss.Status}
				byID[id] = orphan
			}
			orphan.Commits = append(orphan.Commits, orphanCommit{
				SHA:     commit.SHA,
				Date:    commit.Date,
				Subject: commit.Subject,
			})
		}
	}

	orphans := make([]orphanIssue, 0, len(byID))
	for _, orphan := range byID {
		// git log prints newest first; the report reads oldest first so the
		// last entry is always the most recent reference.
		sort.Slice(orphan.Commits, func(i, j int) bool {
			if orphan.Commits[i].Date != orphan.Commits[j].Date {
				return orphan.Commits[i].Date < orphan.Commits[j].Date
			}
			return orphan.Commits[i].SHA < orphan.Commits[j].SHA
		})
		orphans = append(orphans, *orphan)
	}
	sort.Slice(orphans, func(i, j int) bool { return orphans[i].ID < orphans[j].ID })
	return orphans
}

// shortSHA mirrors the seven-character abbreviation git prints by default.
func shortSHA(sha string) string {
	if len(sha) <= 7 {
		return sha
	}
	return sha[:7]
}
