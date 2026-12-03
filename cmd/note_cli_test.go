package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

func TestNoteCmdPositionalArgs(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha"})

	stdout, stderr, err := r.run(t, "note", "1", "waiting", "on", "CI")
	if err != nil {
		t.Fatalf("note failed: %v (stderr: %q)", err, stderr)
	}
	if want := "Appended note to #1\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}

	iss := r.load(t, 1)
	want := "## Note " + issue.Today() + "\n\nwaiting on CI"
	if iss.Body != want {
		t.Errorf("body = %q, want %q", iss.Body, want)
	}
	if iss.Updated != issue.Today() {
		t.Errorf("updated = %q, want today", iss.Updated)
	}
}

func TestNoteCmdAppendsTwice(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Body: "Description"})

	if _, stderr, err := r.run(t, "note", "1", "first"); err != nil {
		t.Fatalf("first note failed: %v (stderr: %q)", err, stderr)
	}
	if _, stderr, err := r.run(t, "note", "1", "second"); err != nil {
		t.Fatalf("second note failed: %v (stderr: %q)", err, stderr)
	}

	body := r.load(t, 1).Body
	for _, want := range []string{"Description", "first", "second"} {
		if !strings.Contains(body, want) {
			t.Errorf("body %q does not contain %q", body, want)
		}
	}
	if strings.Count(body, "## Note "+issue.Today()) != 2 {
		t.Errorf("body = %q, want two dated note headings", body)
	}
}

func TestNoteCmdStdinAndFileDashAgree(t *testing.T) {
	for _, args := range [][]string{
		{"note", "1", "--stdin"},
		{"note", "1", "--file", "-"},
	} {
		r := newCLIRepo(t)
		r.seed(t, &issue.Issue{ID: 1, Title: "Alpha"})

		stdout, stderr, err := r.runStdin(t, "piped note\n", args...)
		if err != nil {
			t.Fatalf("%v failed: %v (stderr: %q)", args, err, stderr)
		}
		if want := "Appended note to #1\n"; stdout != want {
			t.Errorf("%v stdout = %q, want %q", args, stdout, want)
		}
		want := "## Note " + issue.Today() + "\n\npiped note"
		if got := r.load(t, 1).Body; got != want {
			t.Errorf("%v body = %q, want %q", args, got, want)
		}
	}
}

func TestNoteCmdFile(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha"})

	path := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(path, []byte("from a file\n"), 0o644); err != nil {
		t.Fatalf("write note file: %v", err)
	}

	if _, stderr, err := r.run(t, "note", "1", "--file", path); err != nil {
		t.Fatalf("note --file failed: %v (stderr: %q)", err, stderr)
	}
	want := "## Note " + issue.Today() + "\n\nfrom a file"
	if got := r.load(t, 1).Body; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestNoteCmdErrors(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		stdin string
		want  string
	}{
		{"no content", []string{"note", "1"}, "", "note content must not be empty"},
		{"blank positional", []string{"note", "1", "   "}, "", "note content must not be empty"},
		{"blank stdin", []string{"note", "1", "--stdin"}, "  \n\t\n", "note content must not be empty"},
		{"blank file", []string{"note", "1", "--file", "-"}, "\n", "note content must not be empty"},
		{"stdin and file", []string{"note", "1", "--stdin", "--file", "-"}, "x", "mutually exclusive"},
		{"missing issue", []string{"note", "99", "x"}, "", "issue #99 not found"},
		{"invalid id", []string{"note", "abc", "x"}, "", "invalid issue ID"},
		{"missing file", []string{"note", "1", "--file", "/nonexistent/note.md"}, "", "reading note file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newCLIRepo(t)
			r.seed(t, &issue.Issue{ID: 1, Title: "Alpha"})

			_, _, err := r.runStdin(t, tt.stdin, tt.args...)
			if err == nil {
				t.Fatalf("%v returned nil, want error", tt.args)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
			if got := r.load(t, 1).Body; got != "" {
				t.Errorf("body = %q, want it untouched", got)
			}
		})
	}
}

func TestNoteCmdMissingIssueDoesNotCreateFile(t *testing.T) {
	r := newCLIRepo(t)
	before := len(newCmdTestMdFiles(t, r.issuesDir))

	if _, _, err := r.run(t, "note", "99", "x"); err == nil {
		t.Fatal("note for a missing issue returned nil, want error")
	}
	if after := len(newCmdTestMdFiles(t, r.issuesDir)); after != before {
		t.Errorf("issue files = %d, want %d", after, before)
	}
}

func TestNoteCmdStagesChangedFile(t *testing.T) {
	r := newCLIRepo(t)
	r.enableAutoStage(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha"})

	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}

	if _, stderr, err := r.run(t, "note", "1", "waiting on CI"); err != nil {
		t.Fatalf("note failed: %v (stderr: %q)", err, stderr)
	}

	staged := runGitOutput(t, r.root, "diff", "--cached", "--name-only")
	if !slices.Contains(strings.Split(staged, "\n"), ".issues/0001-alpha.md") {
		t.Errorf("staged files = %q, want .issues/0001-alpha.md", staged)
	}
}

// runStdin executes the CLI with stdin replaced by the given text, so
// --stdin and --file - can be tested without touching the real terminal.
func (r *cliRepo) runStdin(t *testing.T, input string, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	file, err := os.CreateTemp(t.TempDir(), "stdin-*")
	if err != nil {
		t.Fatalf("temp stdin: %v", err)
	}
	if _, err := file.WriteString(input); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatalf("seek stdin: %v", err)
	}
	t.Cleanup(func() { _ = file.Close() })

	oldStdin := os.Stdin
	os.Stdin = file
	t.Cleanup(func() { os.Stdin = oldStdin })

	return r.run(t, args...)
}

// runGitOutput runs git in dir and returns its stdout, failing the test on
// error. Used to inspect the index after a command that auto-stages.
func runGitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}

func TestNoteCmdRejectsTextWithStdin(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha"})

	_, _, err := r.runStdin(t, "piped\n", "note", "1", "--stdin", "inline text")
	if err == nil {
		t.Fatal("note with text and --stdin returned nil, want error")
	}
	wantContains(t, "error", err.Error(), "mutually exclusive")
	if got := r.load(t, 1).Body; got != "" {
		t.Errorf("body = %q, want it untouched", got)
	}
}

func TestNoteCmdRejectsEmptyFile(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha"})

	path := filepath.Join(t.TempDir(), "empty.md")
	if err := os.WriteFile(path, []byte("  \n\n"), 0o644); err != nil {
		t.Fatalf("write empty file: %v", err)
	}

	_, _, err := r.run(t, "note", "1", "--file", path)
	if err == nil {
		t.Fatal("note --file with blank content returned nil, want error")
	}
	wantContains(t, "error", err.Error(), "note content must not be empty")
	if got := r.load(t, 1).Body; got != "" {
		t.Errorf("body = %q, want it untouched", got)
	}
}
