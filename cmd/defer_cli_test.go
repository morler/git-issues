package cmd

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/steviee/git-issues/internal/issue"
)

// deferCmdTestNow pins the clock for relative --until values, so +1d and
// tomorrow assert 2026-12-04 instead of depending on when the suite runs.
// It must stay a variable: a const or an inlined time.Now() call would make
// these tests flaky.
var deferCmdTestNow = time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)

// deferWithClock runs the CLI with deferNow pinned for the duration of the
// call, so relative dates resolve against deferCmdTestNow.
func deferWithClock(t *testing.T, r *cliRepo, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	original := deferNow
	deferNow = func() time.Time { return deferCmdTestNow }
	t.Cleanup(func() { deferNow = original })

	return r.run(t, args...)
}

func TestDeferCmdHidesFromNext(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))
	r.seed(t, nextTestIssue(2, "Beta", "open", "medium", nil, nil))

	if _, stderr, err := deferWithClock(t, r, "defer", "1"); err != nil {
		t.Fatalf("defer: %v (stderr: %q)", err, stderr)
	}

	stdout, stderr, err := r.run(t, "next")
	if err != nil {
		t.Fatalf("next: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "next", stdout, "2 medium Beta")
	wantNotContains(t, "next", stdout, "Alpha")
}

func TestDeferCmdPastDateWakesUpWithoutRewrite(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))

	if _, stderr, err := deferWithClock(t, r, "defer", "1", "--until", "2020-01-01"); err != nil {
		t.Fatalf("defer --until past: %v (stderr: %q)", err, stderr)
	}

	// The stored date is day precision and the wake-up is read-time only.
	path := r.load(t, 1).FilePath
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read issue: %v", err)
	}

	stdout, stderr, err := r.run(t, "next")
	if err != nil {
		t.Fatalf("next: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "next", stdout, "1 high Alpha")

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read issue after next: %v", err)
	}
	if got, want := string(after), string(before); got != want {
		t.Errorf("file changed on read:\nwant:\n%s\ngot:\n%s", want, got)
	}
}

func TestDeferCmdUntilTodayIsAlreadyDue(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))

	if _, stderr, err := deferWithClock(t, r, "defer", "1", "--until", "2026-12-03"); err != nil {
		t.Fatalf("defer --until today: %v (stderr: %q)", err, stderr)
	}

	stdout, _, err := r.run(t, "next")
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	wantContains(t, "next", stdout, "1 high Alpha")
}

func TestDeferCmdRelativeDates(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"tomorrow", []string{"defer", "1", "--until", "tomorrow"}, "2026-12-04"},
		{"plus days", []string{"defer", "1", "--until", "+1d"}, "2026-12-04"},
		{"plus weeks", []string{"defer", "1", "--until", "+2w"}, "2026-12-17"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newCLIRepo(t)
			r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))

			_, stderr, err := deferWithClock(t, r, tt.args...)
			if err != nil {
				t.Fatalf("%v: %v (stderr: %q)", tt.args, err, stderr)
			}
			if got := r.load(t, 1).DeferUntil; got != tt.want {
				t.Errorf("defer-until = %q, want %q", got, tt.want)
			}
			if got := r.load(t, 1).Deferred; got {
				t.Errorf("deferred = true, want a dated defer to clear the permanent flag")
			}

			// Future work is hidden until due.
			stdout, _, err := r.run(t, "next")
			if err != nil {
				t.Fatalf("next: %v", err)
			}
			wantNotContains(t, "next", stdout, "Alpha")
		})
	}
}

func TestDeferCmdInvalidUntil(t *testing.T) {
	for _, until := range []string{"someday", "+0d", "+0w", "-1d", "2026-13-01", "2026-12-03T00:00:00Z"} {
		t.Run(until, func(t *testing.T) {
			r := newCLIRepo(t)
			r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))

			_, _, err := deferWithClock(t, r, "defer", "1", "--until", until)
			if err == nil {
				t.Fatalf("defer --until %q returned nil, want error", until)
			}
			wantContains(t, "error", err.Error(), "invalid --until")
			if got := r.load(t, 1).DeferUntil; got != "" {
				t.Errorf("defer-until = %q, want the file untouched", got)
			}
		})
	}
}

func TestDeferCmdReasonAppendsNote(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))

	if _, stderr, err := deferWithClock(t, r, "defer", "1", "--reason", "waiting on upstream"); err != nil {
		t.Fatalf("defer --reason: %v (stderr: %q)", err, stderr)
	}

	body := r.load(t, 1).Body
	wantContains(t, "body", body, "## Note "+issue.Today())
	wantContains(t, "body", body, "waiting on upstream")
}

func TestUndeferCmdRestoresImmediately(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))

	if _, stderr, err := deferWithClock(t, r, "defer", "1", "--until", "2099-12-31"); err != nil {
		t.Fatalf("defer: %v (stderr: %q)", err, stderr)
	}
	if stdout, _, err := r.run(t, "next"); err != nil {
		t.Fatalf("next: %v", err)
	} else {
		wantNotContains(t, "next", stdout, "Alpha")
	}

	stdout, stderr, err := r.run(t, "undefer", "1")
	if err != nil {
		t.Fatalf("undefer: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "undefer", stdout, "Undeferred: #1 Alpha")

	if got := r.load(t, 1); got.Deferred || got.DeferUntil != "" {
		t.Errorf("deferred/defer-until = %v/%q, want both cleared", got.Deferred, got.DeferUntil)
	}

	stdout, _, err = r.run(t, "next")
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	wantContains(t, "next", stdout, "1 high Alpha")
}

func TestDeferCmdListIncludeDeferred(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))
	r.seed(t, nextTestIssue(2, "Beta", "open", "medium", nil, nil))

	if _, stderr, err := deferWithClock(t, r, "defer", "1", "--until", "2099-12-31"); err != nil {
		t.Fatalf("defer: %v (stderr: %q)", err, stderr)
	}

	stdout, _, err := r.run(t, "list", "--format", "ids")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got, want := strings.TrimSpace(stdout), "2"; got != want {
		t.Errorf("list = %q, want only the visible #2", got)
	}

	stdout, _, err = r.run(t, "list", "--format", "ids", "--include-deferred")
	if err != nil {
		t.Fatalf("list --include-deferred: %v", err)
	}
	if got, want := strings.TrimSpace(stdout), "1 2"; got != want {
		t.Errorf("list --include-deferred = %q, want both", got)
	}

	stdout, _, err = r.run(t, "next", "--include-deferred")
	if err != nil {
		t.Fatalf("next --include-deferred: %v", err)
	}
	wantContains(t, "next", stdout, "1 high Alpha")
}

func TestUndeferCmdReasonAppendsNote(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "high", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-01", Deferred: true})

	if _, stderr, err := r.run(t, "undefer", "1", "--reason", "unblocked"); err != nil {
		t.Fatalf("undefer --reason: %v (stderr: %q)", err, stderr)
	}

	body := r.load(t, 1).Body
	wantContains(t, "body", body, "## Note "+issue.Today())
	wantContains(t, "body", body, "unblocked")
}

func TestDeferCmdErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing issue", []string{"defer", "99"}, "issue #99 not found"},
		{"invalid id", []string{"defer", "abc"}, "invalid issue ID"},
		{"extra args", []string{"defer", "1", "extra"}, "accepts 1 arg"},
		{"missing undefer issue", []string{"undefer", "99"}, "issue #99 not found"},
		{"undefer extra args", []string{"undefer", "1", "extra"}, "accepts 1 arg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newCLIRepo(t)
			r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))

			_, _, err := deferWithClock(t, r, tt.args...)
			if err == nil {
				t.Fatalf("%v returned nil, want error", tt.args)
			}
			wantContains(t, "error", err.Error(), tt.want)
		})
	}
}

func TestDeferCmdStagesChangedFile(t *testing.T) {
	r := newCLIRepo(t)
	r.enableAutoStage(t)
	r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))
	if out, err := exec.Command("git", "-C", r.root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}

	if _, stderr, err := deferWithClock(t, r, "defer", "1", "--until", "2099-12-31"); err != nil {
		t.Fatalf("defer: %v (stderr: %q)", err, stderr)
	}

	staged := runGitOutput(t, r.root, "diff", "--cached", "--name-only")
	if !strings.Contains(staged, "0001-alpha.md") {
		t.Errorf("staged = %q, want the deferred issue staged", staged)
	}
}

func TestDeferCmdDoesNotStageWithoutAutoStage(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Alpha", "open", "high", nil, nil))

	if _, stderr, err := deferWithClock(t, r, "defer", "1"); err != nil {
		t.Fatalf("defer: %v (stderr: %q)", err, stderr)
	}

	// auto_stage is off in newCLIRepo, so no git command may run.
	if _, err := exec.Command("git", "-C", r.root, "rev-parse", "--git-dir").Output(); err == nil {
		t.Fatal("defer ran git without auto_stage")
	}
}
