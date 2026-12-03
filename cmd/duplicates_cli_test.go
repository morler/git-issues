package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

// duplicatesTestSeed writes a fixture with near-identical, reordered,
// unrelated and closed titles.
func duplicatesTestSeed(t *testing.T, r *cliRepo) {
	t.Helper()
	r.seed(t, nextTestIssue(1, "Fix login bug", "open", "high", []string{"bug"}, nil))
	r.seed(t, nextTestIssue(2, "Fix the login bug", "open", "medium", nil, nil))
	r.seed(t, nextTestIssue(3, "Add dark mode", "open", "low", nil, nil))
	r.seed(t, nextTestIssue(4, "Bug in login flow", "open", "medium", nil, nil))
	r.seed(t, nextTestIssue(5, "Fix login bug", "closed", "medium", nil, nil))
}

func TestFindDuplicatesCLIRanksNearIdenticalFirst(t *testing.T) {
	r := newCLIRepo(t)
	duplicatesTestSeed(t, r)

	stdout, stderr, err := r.run(t, "find-duplicates", "--format", "json")
	if err != nil {
		t.Fatalf("find-duplicates: %v (stderr: %q)", err, stderr)
	}

	var pairs []issue.DuplicatePair
	if err := json.Unmarshal([]byte(stdout), &pairs); err != nil {
		t.Fatalf("decode duplicates json: %v: %s", err, stdout)
	}
	if len(pairs) == 0 {
		t.Fatal("pairs = 0, want #1/#2 found")
	}
	if pairs[0].A != 1 || pairs[0].B != 2 || pairs[0].Score != 1 {
		t.Errorf("top pair = %+v, want #1 ~ #2 at 1.0", pairs[0])
	}
	// #3 shares nothing and must not appear.
	for _, p := range pairs {
		if p.A == 3 || p.B == 3 {
			t.Errorf("pair = %+v, want the unrelated #3 excluded", p)
		}
	}
}

func TestFindDuplicatesCLITextOutput(t *testing.T) {
	r := newCLIRepo(t)
	duplicatesTestSeed(t, r)

	stdout, stderr, err := r.run(t, "find-duplicates")
	if err != nil {
		t.Fatalf("find-duplicates: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "1.00  #1 Fix login bug  ~  #2 Fix the login bug")
	wantNotContains(t, "stdout", stdout, "#3 Add dark mode")
}

func TestFindDuplicatesCLIExcludesClosedByDefault(t *testing.T) {
	r := newCLIRepo(t)
	duplicatesTestSeed(t, r)

	stdout, _ := runCLIString(t, r, "find-duplicates", "--format", "json")
	// #5 is a closed duplicate of #1/#2 and must stay out of the default set.
	if strings.Contains(stdout, "\"a\": 5") || strings.Contains(stdout, "\"b\": 5") {
		t.Errorf("stdout = %q, want closed #5 excluded", stdout)
	}

	stdout, _ = runCLIString(t, r, "find-duplicates", "--format", "json", "--status", "all")
	if !strings.Contains(stdout, "\"a\": 5") && !strings.Contains(stdout, "\"b\": 5") {
		t.Errorf("stdout = %q, want --status all to include #5", stdout)
	}
}

// runCLIString is a small wrapper for cases that ignore the exit code.
func runCLIString(t *testing.T, r *cliRepo, args ...string) (string, string) {
	t.Helper()
	stdout, stderr, err := r.run(t, args...)
	if err != nil {
		t.Fatalf("%v: %v (stderr: %q)", args, err, stderr)
	}
	return stdout, stderr
}

func TestFindDuplicatesCLIThresholdOneOnlyExactTokenSets(t *testing.T) {
	r := newCLIRepo(t)
	duplicatesTestSeed(t, r)

	stdout, _ := runCLIString(t, r, "find-duplicates", "--format", "json", "--threshold", "1.0")
	var pairs []issue.DuplicatePair
	if err := json.Unmarshal([]byte(stdout), &pairs); err != nil {
		t.Fatalf("decode duplicates json: %v: %s", err, stdout)
	}
	if len(pairs) != 1 || pairs[0].A != 1 || pairs[0].B != 2 {
		t.Errorf("pairs = %+v, want only the exact token set #1 ~ #2", pairs)
	}
}

func TestFindDuplicatesCLIEmptyRepo(t *testing.T) {
	r := newCLIRepo(t)

	stdout, stderr, err := r.run(t, "find-duplicates")
	if err != nil {
		t.Fatalf("find-duplicates: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "No duplicate issues found (threshold 0.50).")

	stdout, _, err = r.run(t, "find-duplicates", "--format", "json")
	if err != nil {
		t.Fatalf("find-duplicates --format json: %v", err)
	}
	if strings.TrimSpace(stdout) != "[]" {
		t.Errorf("json = %q, want []", stdout)
	}
}

func TestFindDuplicatesCLILimit(t *testing.T) {
	r := newCLIRepo(t)
	duplicatesTestSeed(t, r)

	stdout, _ := runCLIString(t, r, "find-duplicates", "--format", "json", "--limit", "1")
	var pairs []issue.DuplicatePair
	if err := json.Unmarshal([]byte(stdout), &pairs); err != nil {
		t.Fatalf("decode duplicates json: %v: %s", err, stdout)
	}
	if len(pairs) != 1 {
		t.Fatalf("pairs = %d, want exactly 1", len(pairs))
	}
	if pairs[0].A != 1 || pairs[0].B != 2 {
		t.Errorf("pair = %+v, want the top-ranked pair kept", pairs[0])
	}
}

func TestFindDuplicatesCLIRelateWritesBothSides(t *testing.T) {
	r := newCLIRepo(t)
	duplicatesTestSeed(t, r)

	stdout, stderr, err := r.run(t, "find-duplicates", "--relate", "--limit", "1")
	if err != nil {
		t.Fatalf("find-duplicates --relate: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Related: #1 ~ #2 duplicates")

	if got := r.load(t, 1).Relations.Duplicates; !slices.Equal(got, []int{2}) {
		t.Errorf("#1 duplicates = %v, want [2]", got)
	}
	if got := r.load(t, 2).Relations.Duplicates; !slices.Equal(got, []int{1}) {
		t.Errorf("#2 duplicates = %v, want [1]", got)
	}
}

func TestFindDuplicatesCLIWithoutRelateDoesNotWrite(t *testing.T) {
	r := newCLIRepo(t)
	duplicatesTestSeed(t, r)

	before, err := os.ReadDir(r.issuesDir)
	if err != nil {
		t.Fatalf("read issues dir: %v", err)
	}
	hashes := make(map[string]string, len(before))
	for _, entry := range before {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.issuesDir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		hashes[entry.Name()] = string(data)
	}

	if _, _, err := r.run(t, "find-duplicates"); err != nil {
		t.Fatalf("find-duplicates: %v", err)
	}

	for name, want := range hashes {
		data, err := os.ReadFile(filepath.Join(r.issuesDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got := string(data); got != want {
			t.Errorf("%s changed without --relate; the command must only report", name)
		}
	}
}

func TestFindDuplicatesCLIRelateStagesClaimedIssue(t *testing.T) {
	r := newCLIRepo(t)
	r.enableAutoStage(t)
	duplicatesTestSeed(t, r)
	if out, err := exec.Command("git", "-C", r.root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}

	if _, stderr, err := r.run(t, "find-duplicates", "--relate", "--limit", "1"); err != nil {
		t.Fatalf("find-duplicates --relate: %v (stderr: %q)", err, stderr)
	}

	staged := runGitOutput(t, r.root, "diff", "--cached", "--name-only")
	for _, want := range []string{"0001-fix-login-bug.md", "0002-fix-the-login-bug.md"} {
		wantContains(t, "staged", staged, want)
	}
}

func TestFindDuplicatesCLIInvalidFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"negative threshold", []string{"find-duplicates", "--threshold", "-0.1"}, "invalid --threshold"},
		{"threshold above one", []string{"find-duplicates", "--threshold", "1.5"}, "invalid --threshold"},
		{"negative limit", []string{"find-duplicates", "--limit", "-1"}, "invalid --limit"},
		{"unknown status", []string{"find-duplicates", "--status", "yaml"}, "invalid status"},
		{"unknown format", []string{"find-duplicates", "--format", "yaml"}, "invalid format"},
		{"positional", []string{"find-duplicates", "extra"}, "unknown command"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newCLIRepo(t)
			duplicatesTestSeed(t, r)

			_, _, err := r.run(t, tt.args...)
			if err == nil {
				t.Fatalf("%v returned nil, want error", tt.args)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}
