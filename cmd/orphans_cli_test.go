package cmd

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

func TestOrphanRefPattern(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"ref", "ref #12", []string{"12"}},
		{"refs without hash", "refs 12", []string{"12"}},
		{"closes", "closes #3", []string{"3"}},
		{"fixes", "fixes #7", []string{"7"}},
		{"resolves", "resolves #9", []string{"9"}},
		{"uppercase", "CLOSES #4", []string{"4"}},
		{"colon", "Fixes: #5", []string{"5"}},
		{"multiple", "ref #1 ref #2", []string{"1", "2"}},
		{"bare hash is not a reference", "see #42", nil},
		{"bare number is not a reference", "closed 42 things", nil},
		{"word boundary before ref", "prefixed #8", nil},
		{"no mention", "plain subject", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, match := range orphanRefPattern.FindAllStringSubmatch(tt.text, -1) {
				got = append(got, match[1])
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("references in %q = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

const orphansCommitOutput = "aaaaaaa\x1f2026-12-01\x1fref #1\x1fbody\x1e" +
	"bbbbbbb\x1f2026-12-02\x1fcloses #2\x1fnothing here\x1e" +
	"ccccccc\x1f2026-12-03\x1fplain subject\x1fno references\x1e"

func TestParseCommitRecords(t *testing.T) {
	records := parseCommitRecords(orphansCommitOutput)
	if len(records) != 3 {
		t.Fatalf("records = %d, want 3", len(records))
	}
	want := commitRecord{SHA: "bbbbbbb", Date: "2026-12-02", Subject: "closes #2", Body: "nothing here"}
	if records[1] != want {
		t.Errorf("record = %+v, want %+v", records[1], want)
	}
}

func TestParseCommitRecordsDropsEmptyAndMalformed(t *testing.T) {
	for _, output := range []string{"", "\x1e", "\x1e\x1e\x1e"} {
		if records := parseCommitRecords(output); len(records) != 0 {
			t.Errorf("parseCommitRecords(%q) = %v, want none", output, records)
		}
	}

	// Fewer than four fields cannot be a commit record.
	if records := parseCommitRecords("deadbeef\x1f2026-12-03\x1fsubject\x1e"); len(records) != 0 {
		t.Errorf("malformed record parsed as %v, want none", records)
	}
}

func TestReferencedIDsScansSubjectAndBody(t *testing.T) {
	commit := commitRecord{
		SHA:     "aaaaaaa",
		Subject: "feat: do the thing (ref #7)",
		Body:    "Longer explanation, closes #7 and fixes #8. Unrelated #9.",
	}

	got := referencedIDs(commit)
	if want := []int{7, 8}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("referencedIDs = %v, want %v", got, want)
	}
}

func TestCollectOrphans(t *testing.T) {
	open := map[int]*issue.Issue{
		1: {ID: 1, Title: "Alpha", Status: issue.StatusOpen},
		2: {ID: 2, Title: "Beta", Status: issue.StatusInProgress},
	}
	commits := []commitRecord{
		{SHA: "aaaaaaa", Date: "2026-12-01", Subject: "ref #1"},
		{SHA: "bbbbbbb", Date: "2026-12-02", Subject: "ref #2"},
		{SHA: "ccccccc", Date: "2026-12-03", Subject: "ref #1"},
		{SHA: "ddddddd", Date: "2026-12-04", Subject: "ref #99"},
	}

	orphans := collectOrphans(commits, open)
	if len(orphans) != 2 {
		t.Fatalf("orphans = %v, want 2 entries", orphans)
	}
	if orphans[0].ID != 1 || orphans[1].ID != 2 {
		t.Errorf("orphans = %v, want them ordered by ID", orphans)
	}
	if len(orphans[0].Commits) != 2 {
		t.Fatalf("#1 commits = %v, want 2", orphans[0].Commits)
	}
	if got := orphans[0].Commits[0].Subject; got != "ref #1" {
		t.Errorf("first #1 commit subject = %q, want the oldest reference", got)
	}
	if got := orphans[0].Commits[1].Date; got != "2026-12-03" {
		t.Errorf("last #1 commit date = %q, want the newest reference", got)
	}
}

func TestOrphansCLIListsOpenReferencedIssue(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen})
	r.seed(t, &issue.Issue{ID: 2, Title: "Beta", Status: issue.StatusOpen})
	r.seed(t, &issue.Issue{ID: 3, Title: "Gamma", Status: issue.StatusClosed, Closed: "2026-12-01"})

	origin := t.TempDir()
	sub := origin + "/repo"
	if out, err := exec.Command("git", "init", "-q", origin).CombinedOutput(); err != nil {
		t.Fatalf("git init origin: %v: %s", err, out)
	}
	_ = os.MkdirAll(sub, 0o755)
	if out, err := exec.Command("git", "-C", origin, "config", "user.name", "Test").CombinedOutput(); err != nil {
		t.Fatalf("configure origin: %v: %s", err, out)
	}
	if out, err := exec.Command("git", "-C", origin, "config", "user.email", "test@example.com").CombinedOutput(); err != nil {
		t.Fatalf("configure origin: %v: %s", err, out)
	}
	if out, err := exec.Command("git", "-C", origin, "checkout", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("checkout main: %v: %s", err, out)
	}
	for _, message := range []string{"feat: first (ref #1)", "feat: second (closes #2)", "feat: closed one (ref #3)", "chore: no reference"} {
		if out, err := exec.Command("git", "-C", origin, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-q", "--allow-empty", "-m", message).CombinedOutput(); err != nil {
			t.Fatalf("commit: %v: %s", err, out)
		}
	}

	// Use the test issues dir but run git against the origin worktree by
	// replacing the repository root: move .issues into the git worktree.
	if out, err := exec.Command("cp", "-r", r.issuesDir, sub+"/.issues").CombinedOutput(); err != nil {
		t.Fatalf("copy issues: %v: %s", err, out)
	}
	t.Chdir(sub)

	stdout, stderr, err := r.run(t, "orphans")
	if err != nil {
		t.Fatalf("orphans: %v (stderr: %q)", err, stderr)
	}
	for _, want := range []string{"#1 Alpha [open]", "#2 Beta [open]"} {
		wantContains(t, "stdout", stdout, want)
	}
	if strings.Contains(stdout, "#3 Gamma") {
		t.Errorf("stdout = %q, want closed #3 omitted", stdout)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %s", stderr)
	}
}

func TestOrphansCLIRejectsUnknownFormat(t *testing.T) {
	repo := newCLIRepo(t)
	repo.seed(t, &issue.Issue{ID: 1, Title: "Alpha"})

	_, stderr, err := repo.run(t, "orphans", "--format", "yaml")
	if err == nil {
		t.Fatal("orphans --format yaml returned nil, want error")
	}
	wantContains(t, "error", err.Error(), "invalid format")
	if stderr != "" {
		t.Errorf("unexpected stderr: %s", stderr)
	}
}

func TestCollectOrphansSortsCommitsOldestFirst(t *testing.T) {
	open := map[int]*issue.Issue{1: {ID: 1, Title: "Alpha", Status: issue.StatusOpen}}
	// git log yields newest first, which must not leak into the report order.
	commits := []commitRecord{
		{SHA: "ccccccc", Date: "2026-12-03", Subject: "ref #1"},
		{SHA: "aaaaaaa", Date: "2026-12-01", Subject: "ref #1"},
		{SHA: "bbbbbbb", Date: "2026-12-02", Subject: "ref #1"},
	}

	orphans := collectOrphans(commits, open)
	if len(orphans) != 1 || len(orphans[0].Commits) != 3 {
		t.Fatalf("orphans = %v, want one issue with three commits", orphans)
	}
	for i, want := range []string{"2026-12-01", "2026-12-02", "2026-12-03"} {
		if got := orphans[0].Commits[i].Date; got != want {
			t.Errorf("commit %d date = %q, want %q", i, got, want)
		}
	}
}
