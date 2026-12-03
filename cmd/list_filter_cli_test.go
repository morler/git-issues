package cmd

import (
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

// listFilterSeed writes five issues so the OR/AND/glob/title filters can each
// be distinguished from the others in one fixture.
func listFilterSeed(t *testing.T, r *cliRepo) {
	t.Helper()
	r.seed(t, &issue.Issue{ID: 1, Title: "Fix login bug", Status: issue.StatusOpen, Priority: "high", Labels: []string{"bug", "auth"}})
	r.seed(t, &issue.Issue{ID: 2, Title: "Add dark mode", Status: issue.StatusOpen, Priority: "medium", Labels: []string{"feature", "ui"}})
	r.seed(t, &issue.Issue{ID: 3, Title: "Pay down tech debt", Status: issue.StatusOpen, Priority: "low", Labels: []string{"tech-debt"}})
	r.seed(t, &issue.Issue{ID: 4, Title: "Rotate auth keys", Status: issue.StatusOpen, Priority: "high", Labels: []string{"auth"}})
	r.seed(t, &issue.Issue{ID: 5, Title: "Closed item", Status: issue.StatusClosed, Priority: "low", Labels: []string{"bug"}, Closed: "2026-01-05"})
}

func TestListCmdLabelOrSemantics(t *testing.T) {
	r := newCLIRepo(t)
	listFilterSeed(t, r)

	stdout, stderr, err := r.run(t, "list", "--format", "ids", "--label", "bug", "--label", "auth")
	if err != nil {
		t.Fatalf("list: %v (stderr: %q)", err, stderr)
	}
	// OR: any matching label is enough.
	if got, want := strings.TrimSpace(stdout), "1 4"; got != want {
		t.Errorf("ids = %q, want %q", got, want)
	}
}

func TestListCmdLabelAllRequiresEveryLabel(t *testing.T) {
	r := newCLIRepo(t)
	listFilterSeed(t, r)

	stdout, stderr, err := r.run(t, "list", "--format", "ids", "--label-all", "bug", "--label-all", "auth")
	if err != nil {
		t.Fatalf("list --label-all: %v (stderr: %q)", err, stderr)
	}
	if got, want := strings.TrimSpace(stdout), "1"; got != want {
		t.Errorf("ids = %q, want %q", got, want)
	}
}

func TestListCmdLabelAndLabelAllCombine(t *testing.T) {
	r := newCLIRepo(t)
	listFilterSeed(t, r)

	// OR picks 1 and 4; AND requires auth, so 1 survives.
	stdout, stderr, err := r.run(t, "list", "--format", "ids", "--label", "bug", "--label-all", "auth")
	if err != nil {
		t.Fatalf("list combined: %v (stderr: %q)", err, stderr)
	}
	if got, want := strings.TrimSpace(stdout), "1"; got != want {
		t.Errorf("ids = %q, want %q", got, want)
	}
}

func TestListCmdLabelPattern(t *testing.T) {
	r := newCLIRepo(t)
	listFilterSeed(t, r)

	stdout, stderr, err := r.run(t, "list", "--format", "ids", "--label-pattern", "tech-*")
	if err != nil {
		t.Fatalf("list --label-pattern: %v (stderr: %q)", err, stderr)
	}
	if got, want := strings.TrimSpace(stdout), "3"; got != want {
		t.Errorf("ids = %q, want %q", got, want)
	}

	// The glob must not match a label that merely lacks the prefix.
	if strings.Contains(stdout, "5") {
		t.Errorf("ids = %q, want no match for plain bug", stdout)
	}
}

func TestListCmdTitleContainsCaseInsensitive(t *testing.T) {
	r := newCLIRepo(t)
	listFilterSeed(t, r)

	// Only #4 has "auth" in its title; uppercase input must still match.
	stdout, stderr, err := r.run(t, "list", "--format", "ids", "--title-contains", "AUTH")
	if err != nil {
		t.Fatalf("list --title-contains: %v (stderr: %q)", err, stderr)
	}
	if got, want := strings.TrimSpace(stdout), "4"; got != want {
		t.Errorf("ids = %q, want %q", got, want)
	}
}

func TestListCmdLimitTruncatesAfterSort(t *testing.T) {
	r := newCLIRepo(t)
	listFilterSeed(t, r)

	// Sorted by priority then ID: 1 and 4 are high, 2 medium, 3 low.
	stdout, stderr, err := r.run(t, "list", "--format", "ids", "--limit", "2")
	if err != nil {
		t.Fatalf("list --limit: %v (stderr: %q)", err, stderr)
	}
	if got, want := strings.TrimSpace(stdout), "1 4"; got != want {
		t.Errorf("ids = %q, want the first two sorted IDs %q", got, want)
	}

	lines := strings.Split(strings.TrimSpace(stdout), " ")
	if len(lines) != 2 {
		t.Errorf("lines = %d, want exactly 2", len(lines))
	}
}

func TestListCmdInvalidNewFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"negative limit", []string{"list", "--limit", "-1"}, "invalid --limit"},
		{"bad glob", []string{"list", "--label-pattern", "["}, "invalid --label-pattern"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newCLIRepo(t)
			listFilterSeed(t, r)

			_, _, err := r.run(t, tt.args...)
			if err == nil {
				t.Fatalf("%v returned nil, want error", tt.args)
			}
			wantContains(t, "error", err.Error(), tt.want)
		})
	}
}

func TestListCmdEmptyMessageMentionsNewFilters(t *testing.T) {
	r := newCLIRepo(t)
	listFilterSeed(t, r)

	_, _, err := r.run(t, "list", "--label-pattern", "nope-*")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	stdout, _, _ := r.run(t, "list", "--label-pattern", "nope-*")
	if !strings.Contains(stdout, "No matching issues found.") {
		t.Errorf("stdout = %q, want the filtered empty message", stdout)
	}
}
