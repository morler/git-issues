package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

// historyCommitsOutput mirrors git log --format=%h%x09%ad%x09%s, newest first.
const historyCommitsOutput = "aaaaaaa\t2026-12-03\tfeat: third@@NL@@" +
	"bbbbbbb\t2026-12-02\tfeat: second@@NL@@" +
	"ccccccc\t2026-12-01\tfeat: first@@NL@@"

// historyPatchOutput appends the diff git prints after each header.
const historyPatchOutput = "aaaaaaa\t2026-12-03\tfeat: third@@NL@@" +
	"--- a/.issues/0001-alpha.md@@NL@@" +
	"+++ b/.issues/0001-alpha.md@@NL@@" +
	"@@ -1,3 +1,5 @@@@NL@@" +
	" body@@NL@@" +
	"+new line@@NL@@"

func TestParseHistoryCommits(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   []historyCommit
	}{
		{
			name:   "headers only",
			output: strings.ReplaceAll(historyCommitsOutput, "@@NL@@", "\n"),
			want: []historyCommit{
				{SHA: "aaaaaaa", Date: "2026-12-03", Subject: "feat: third"},
				{SHA: "bbbbbbb", Date: "2026-12-02", Subject: "feat: second"},
				{SHA: "ccccccc", Date: "2026-12-01", Subject: "feat: first"},
			},
		},
		{
			name:   "patch output keeps only headers",
			output: strings.ReplaceAll(historyPatchOutput, "@@NL@@", "\n"),
			want:   []historyCommit{{SHA: "aaaaaaa", Date: "2026-12-03", Subject: "feat: third"}},
		},
		{"empty", "", nil},
		{"blank lines", "\n\n", nil},
		{"malformed header", "deadbeef\n", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseHistoryCommits(tt.output)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("parseHistoryCommits() = %v, want %v", got, tt.want)
			}
		})
	}
}

// historyTestRepo builds a git worktree with .issues, commits the seed twice
// and returns the repo plus the issue file path.
func historyTestRepo(t *testing.T) (*cliRepo, string) {
	t.Helper()
	r := newCLIRepo(t)
	seed := r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen})

	git := func(args ...string) {
		t.Helper()
		all := append([]string{"-C", r.root, "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)
		if out, err := exec.Command("git", all...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q")
	git("checkout", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "feat: first (ref #1)")

	updated := r.load(t, 1)
	updated.Body = "Changed body"
	if err := issue.Save(r.issuesDir, updated); err != nil {
		t.Fatalf("save: %v", err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "feat: second (ref #1)")

	return r, seed.FilePath
}

func TestHistoryCLIListsCommits(t *testing.T) {
	r, _ := historyTestRepo(t)

	stdout, stderr, err := r.run(t, "history", "1")
	if err != nil {
		t.Fatalf("history: %v (stderr: %q)", err, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 2 {
		t.Fatalf("history lines = %d, want 2 (stdout: %q)", len(lines), stdout)
	}
	if !strings.Contains(lines[0], "feat: second (ref #1)") {
		t.Errorf("first line = %q, want the newest commit", lines[0])
	}
	if !strings.Contains(lines[1], "feat: first (ref #1)") {
		t.Errorf("second line = %q, want the oldest commit", lines[1])
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %s", stderr)
	}
}

func TestHistoryCLIJSON(t *testing.T) {
	r, _ := historyTestRepo(t)

	stdout, stderr, err := r.run(t, "history", "1", "--format", "json")
	if err != nil {
		t.Fatalf("history --format json: %v (stderr: %q)", err, stderr)
	}
	var commits []historyCommit
	if err := json.Unmarshal([]byte(stdout), &commits); err != nil {
		t.Fatalf("decode json: %v: %s", err, stdout)
	}
	if len(commits) != 2 {
		t.Fatalf("commits = %d, want 2", len(commits))
	}
	if commits[0].Subject != "feat: second (ref #1)" {
		t.Errorf("newest subject = %q", commits[0].Subject)
	}
	if len(commits[0].SHA) != 7 {
		t.Errorf("sha = %q, want 7 characters", commits[0].SHA)
	}
}

func TestHistoryCLILimit(t *testing.T) {
	r, _ := historyTestRepo(t)

	stdout, stderr, err := r.run(t, "history", "1", "--limit", "1")
	if err != nil {
		t.Fatalf("history --limit 1: %v (stderr: %q)", err, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 1 {
		t.Fatalf("lines = %v, want 1", lines)
	}
	if !strings.Contains(lines[0], "feat: second (ref #1)") {
		t.Errorf("line = %q, want the newest commit", lines[0])
	}
}

func TestHistoryCLIPatch(t *testing.T) {
	r, _ := historyTestRepo(t)

	stdout, stderr, err := r.run(t, "history", "1", "--patch")
	if err != nil {
		t.Fatalf("history --patch: %v (stderr: %q)", err, stderr)
	}
	if !strings.Contains(stdout, "@@ ") {
		t.Errorf("stdout = %q, want a diff hunk header", stdout)
	}
	if !strings.Contains(stdout, "+Changed body") {
		t.Errorf("stdout = %q, want the changed line", stdout)
	}
}

func TestHistoryCLIUncommittedIssue(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen})

	if out, err := exec.Command("git", "-C", r.root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}

	stdout, stderr, err := r.run(t, "history", "1")
	if err != nil {
		t.Fatalf("history: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "No history for #1 (file is not committed yet).")

	stdout, _, err = r.run(t, "history", "1", "--format", "json")
	if err != nil {
		t.Fatalf("history --format json: %v", err)
	}
	if strings.TrimSpace(stdout) != "[]" {
		t.Errorf("json = %q, want []", stdout)
	}
}

func TestHistoryCLIDeletedIssue(t *testing.T) {
	r, path := historyTestRepo(t)

	// Remove the file but keep the commits, so the -440 suffix must be resolved
	// from git rather than from disk.
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove issue file: %v", err)
	}

	stdout, stderr, err := r.run(t, "history", "1")
	if err != nil {
		t.Fatalf("history deleted: %v (stderr: %q)", err, stderr)
	}
	if !strings.Contains(stdout, "feat: first (ref #1)") || !strings.Contains(stdout, "feat: second (ref #1)") {
		t.Errorf("stdout = %q, want both commits via --follow", stdout)
	}
}

func TestHistoryCLIErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing issue", []string{"history", "99"}, "issue #99 not found"},
		{"invalid id", []string{"history", "abc"}, "invalid issue ID"},
		{"bad format", []string{"history", "1", "--format", "yaml"}, "invalid format"},
		{"negative limit", []string{"history", "1", "--limit", "-1"}, "invalid --limit"},
		{"patch and json", []string{"history", "1", "--patch", "--format", "json"}, "mutually exclusive"},
		{"extra args", []string{"history", "1", "extra"}, "accepts 1 arg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := historyTestRepo(t)
			_, _, err := r.run(t, tt.args...)
			if err == nil {
				t.Fatalf("%v returned nil, want error", tt.args)
			}
			wantContains(t, "error", err.Error(), tt.want)
		})
	}
}

func TestHistoryCLIOutsideGitRepo(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen})

	// The temp dir is not a git worktree; git rev-parse must fail clearly.
	_, _, err := r.run(t, "history", "1")
	if err == nil {
		t.Fatal("history outside a git repo returned nil, want error")
	}
	wantContains(t, "error", err.Error(), "not inside a git repository")
}

func TestIssueRelPathRejectsOutsideRoot(t *testing.T) {
	repoRoot := t.TempDir()
	other := t.TempDir()

	if _, err := issueRelPath(repoRoot, other, 1); err == nil {
		t.Fatal("issueRelPath with an outside path returned nil, want error")
	}
}

func TestHistoryCLIEmptyGitRepo(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen})
	if out, err := exec.Command("git", "-C", r.root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}

	// An unborn branch is a brand-new repo, not a broken history: the file is
	// simply not committed yet.
	stdout, stderr, err := r.run(t, "history", "1")
	if err != nil {
		t.Fatalf("history in an empty repo: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "No history for #1 (file is not committed yet).")
	if stderr != "" {
		t.Errorf("unexpected stderr: %s", stderr)
	}

	stdout, _, err = r.run(t, "history", "1", "--format", "json")
	if err != nil {
		t.Fatalf("history --format json in an empty repo: %v", err)
	}
	if strings.TrimSpace(stdout) != "[]" {
		t.Errorf("json = %q, want []", stdout)
	}
}
