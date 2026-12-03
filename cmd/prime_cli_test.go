package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

// primeFixture builds a chain 1 blocks 2 blocks 3 plus a lone issue and a
// closed blocker. #1 and #4 are ready, #2 and #3 are blocked by the chain,
// and closed #5 is neither.
func primeFixture() []*issue.Issue {
	return []*issue.Issue{
		layerIssue(1, "Root", issue.StatusOpen, "high", []int{2}, nil),
		layerIssue(2, "Mid", issue.StatusInProgress, "medium", []int{3}, []int{1}),
		layerIssue(3, "Leaf", issue.StatusOpen, "low", nil, []int{2}),
		layerIssue(4, "Lone", issue.StatusOpen, "critical", nil, nil),
		layerIssue(5, "Closed blocker", issue.StatusClosed, "low", nil, nil),
	}
}

func TestBuildPrime(t *testing.T) {
	report := buildPrime(primeFixture())

	if report.ReadyCount != 2 || report.BlockedCount != 2 {
		t.Errorf("ready/blocked = %d/%d, want 2/2", report.ReadyCount, report.BlockedCount)
	}
	if report.ByStatus["open"] != 3 || report.ByStatus["in-progress"] != 1 {
		t.Errorf("by_status = %v, want open 3 and in-progress 1", report.ByStatus)
	}
	if report.ByStatus["closed"] != 1 || report.ByStatus["wontfix"] != 0 {
		t.Errorf("by_status = %v, want closed 1 and wontfix 0", report.ByStatus)
	}

	// #1 Root is high but #4 Lone is critical, so the lone issue wins.
	if report.Next == nil || report.Next.ID != 4 {
		t.Fatalf("next = %+v, want #4 Lone", report.Next)
	}
}

func TestBuildPrimeEmpty(t *testing.T) {
	report := buildPrime(nil)

	if report.Next != nil {
		t.Errorf("next = %+v, want nil on an empty database", report.Next)
	}
	if report.ReadyCount != 0 || report.BlockedCount != 0 {
		t.Errorf("ready/blocked = %d/%d, want 0/0", report.ReadyCount, report.BlockedCount)
	}
	for _, status := range statStatuses {
		if report.ByStatus[status] != 0 {
			t.Errorf("by_status[%s] = %d, want 0", status, report.ByStatus[status])
		}
	}
}

func TestPrimeLinesStable(t *testing.T) {
	report := buildPrime(primeFixture())

	first := strings.Join(primeLines(report), "\n")
	second := strings.Join(primeLines(report), "\n")
	if first != second {
		t.Errorf("primeLines is not stable:\n%s\n%s", first, second)
	}

	for _, want := range []string{
		"git-issues prime",
		"schema: status open|in-progress|closed|wontfix; priority low|medium|high|critical",
		"Next",
		"#4  Lone [open, critical]",
		"Ready:   2",
		"Blocked: 2",
		"open                3",
		"Workflow",
		"issues next",
		"issues claim",
		"issues done",
		"Full context: .issues/.agent.md",
	} {
		wantContains(t, "lines", first, want)
	}
}

func TestPrimeLinesEmptyHasNoIssue(t *testing.T) {
	lines := strings.Join(primeLines(buildPrime(nil)), "\n")
	wantContains(t, "lines", lines, "No actionable issues found.")
	if strings.Contains(lines, "#0") {
		t.Errorf("lines =\n%s\nwant no placeholder issue", lines)
	}
}

// primeTestRepo seeds primeFixture into a fresh CLI repo.
func primeTestRepo(t *testing.T) *cliRepo {
	t.Helper()
	r := newCLIRepo(t)
	for _, iss := range primeFixture() {
		r.seedRaw(t, iss)
	}
	return r
}

func TestPrimeCmdTextStaysUnderMaxLines(t *testing.T) {
	for _, maxLines := range []int{8, 10, 12} {
		t.Run(fmt.Sprintf("max-lines %d", maxLines), func(t *testing.T) {
			r := primeTestRepo(t)

			stdout, stderr, err := r.run(t, "prime", "--max-lines", fmt.Sprintf("%d", maxLines))
			if err != nil {
				t.Fatalf("prime --max-lines %d: %v (stderr: %q)", maxLines, err, stderr)
			}
			if got := len(strings.Split(strings.TrimRight(stdout, "\n"), "\n")); got > maxLines {
				t.Errorf("max-lines %d produced %d lines:\n%s", maxLines, got, stdout)
			}
			wantContains(t, "stdout", stdout, "truncated; run issues prime --max-lines 0")
		})
	}
}

func TestPrimeCmdMaxLinesZeroIsFull(t *testing.T) {
	r := primeTestRepo(t)

	stdout, stderr, err := r.run(t, "prime", "--max-lines", "0")
	if err != nil {
		t.Fatalf("prime --max-lines 0: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Full context: .issues/.agent.md")
	if strings.Contains(stdout, "truncated") {
		t.Errorf("stdout = %q, want no truncation with 0", stdout)
	}
}

func TestPrimeCmdJSONFieldsAreStable(t *testing.T) {
	r := primeTestRepo(t)

	stdout, stderr, err := r.run(t, "prime", "--format", "json")
	if err != nil {
		t.Fatalf("prime --format json: %v (stderr: %q)", err, stderr)
	}

	var report primeReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode prime json: %v: %s", err, stdout)
	}
	if report.Next == nil || report.Next.ID != 4 {
		t.Errorf("next = %+v, want #4", report.Next)
	}
	if report.ReadyCount != 2 || report.BlockedCount != 2 {
		t.Errorf("ready/blocked = %d/%d, want 2/2", report.ReadyCount, report.BlockedCount)
	}
	for _, field := range []string{"next", "ready_count", "blocked_count", "by_status"} {
		wantContains(t, "json", stdout, "\""+field+"\"")
	}
	if strings.Contains(stdout, "by_label") {
		t.Errorf("json = %q, want no by_label", stdout)
	}
}

func TestPrimeCmdJSONNilNextIsNull(t *testing.T) {
	r := newCLIRepo(t)

	stdout, _, err := r.run(t, "prime", "--format", "json")
	if err != nil {
		t.Fatalf("prime --format json: %v", err)
	}
	if !strings.Contains(stdout, "\"next\": null") {
		t.Errorf("json = %q, want next null", stdout)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("decode prime json: %v", err)
	}
	// Only next may be null. A null count would mean the fields are missing,
	// so check the counts themselves rather than any null in the document.
	for _, field := range []string{"ready_count", "blocked_count"} {
		if got := string(raw[field]); got == "null" || got == "" {
			t.Errorf("json[%s] = %q, want a number", field, got)
		}
	}
}

func TestPrimeCmdRejectsBadFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown format", []string{"prime", "--format", "yaml"}, "invalid format"},
		{"negative max-lines", []string{"prime", "--max-lines", "-1"}, "invalid --max-lines"},
		{"positional", []string{"prime", "extra"}, "unknown command"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := primeTestRepo(t)

			_, stderr, err := r.run(t, tt.args...)
			if err == nil {
				t.Fatalf("%v returned nil, want error", tt.args)
			}
			wantContains(t, "error", err.Error(), tt.want)
			if stderr != "" {
				t.Errorf("unexpected stderr: %s", stderr)
			}
		})
	}
}

func TestPrimeCmdDoesNotModifyFiles(t *testing.T) {
	r := primeTestRepo(t)

	before := make(map[string]string)
	for _, iss := range primeFixture() {
		// seedRaw assigns FilePath; the fixture values are nil until written.
		seeded := r.seedRaw(t, iss)
		data, err := os.ReadFile(seeded.FilePath)
		if err != nil {
			t.Fatalf("read %s: %v", seeded.FilePath, err)
		}
		before[seeded.FilePath] = string(data)
	}

	if _, _, err := r.run(t, "prime"); err != nil {
		t.Fatalf("prime: %v", err)
	}

	for path, want := range before {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if got := string(data); got != want {
			t.Errorf("%s changed; prime must be read-only", path)
		}
	}
}
