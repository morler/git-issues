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

// closeSuggestFixture builds a diamond: 1 blocks 2 and 3, and 2 and 3 block 4,
// so closing 1 unlocks 2 and 3 but 4 stays blocked until both land.
func closeSuggestFixture(t *testing.T, r *cliRepo) {
	t.Helper()
	r.seed(t, nextTestIssue(1, "Root", "open", "high", nil, nil))
	r.seed(t, nextTestIssue(2, "Left", "open", "medium", nil, []int{1}))
	r.seed(t, nextTestIssue(3, "Right", "open", "medium", nil, []int{1}))
	r.seed(t, nextTestIssue(4, "Join", "open", "medium", nil, []int{2, 3}))
	if _, stderr, err := r.run(t, "relate", "1", "blocks", "2"); err != nil {
		t.Fatalf("relate 1 blocks 2: %v (stderr: %q)", err, stderr)
	}
	if _, stderr, err := r.run(t, "relate", "1", "blocks", "3"); err != nil {
		t.Fatalf("relate 1 blocks 3: %v (stderr: %q)", err, stderr)
	}
	if _, stderr, err := r.run(t, "relate", "2", "blocks", "4"); err != nil {
		t.Fatalf("relate 2 blocks 4: %v (stderr: %q)", err, stderr)
	}
	if _, stderr, err := r.run(t, "relate", "3", "blocks", "4"); err != nil {
		t.Fatalf("relate 3 blocks 4: %v (stderr: %q)", err, stderr)
	}
}

func TestCloseCmdSuggestNext(t *testing.T) {
	r := newCLIRepo(t)
	closeSuggestFixture(t, r)

	stdout, stderr, err := r.run(t, "close", "1", "--suggest-next")
	if err != nil {
		t.Fatalf("close --suggest-next: %v (stderr: %q)", err, stderr)
	}
	for _, want := range []string{"Closed: #1\n", "Unblocked: #2 Left\n", "Unblocked: #3 Right\n"} {
		wantContains(t, "stdout", stdout, want)
	}
	// #4 is joined by #2 and #3: closing #1 alone must not claim it.
	wantNotContains(t, "stdout", stdout, "Unblocked: #4")

	if got := r.load(t, 2).Status; got != issue.StatusOpen {
		t.Errorf("#2 status = %q, want open without --claim-next", got)
	}
}

func TestCloseCmdClaimNextClaimsFirst(t *testing.T) {
	r := newCLIRepo(t)
	closeSuggestFixture(t, r)

	stdout, stderr, err := r.run(t, "close", "1", "--claim-next")
	if err != nil {
		t.Fatalf("close --claim-next: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Claimed: #2 Left")
	// The rest of the unlocked set is still reported.
	wantContains(t, "stdout", stdout, "Unblocked: #3 Right")

	if got := r.load(t, 2).Status; got != issue.StatusInProgress {
		t.Errorf("#2 status = %q, want in-progress", got)
	}
	if got := r.load(t, 2).Closed; got != "" {
		t.Errorf("#2 closed = %q, want it cleared", got)
	}
	if got := r.load(t, 3).Status; got != issue.StatusOpen {
		t.Errorf("#3 status = %q, want it left open", got)
	}
}

func TestCloseCmdSuggestNextSilentWhenNothingUnblocked(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Lonely", "open", "high", nil, nil))

	stdout, stderr, err := r.run(t, "close", "1", "--suggest-next")
	if err != nil {
		t.Fatalf("close --suggest-next: %v (stderr: %q)", err, stderr)
	}
	if want := "Closed: #1\n"; stdout != want {
		t.Errorf("stdout = %q, want only the close line", stdout)
	}

	stdout, _, err = r.run(t, "close", "2", "--claim-next")
	if err == nil {
		t.Fatal("close of a missing issue returned nil, want error")
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing before the error", stdout)
	}
}

func TestCloseCmdSuggestNextWithForce(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Root", "open", "high", nil, nil))
	r.seed(t, nextTestIssue(2, "Child", "open", "medium", nil, []int{1}))
	r.seed(t, nextTestIssue(3, "Grandchild", "open", "medium", nil, []int{2}))

	// Closing #2 with --force while #1 is open still reports what it unlocked.
	stdout, stderr, err := r.run(t, "close", "2", "--force", "--suggest-next")
	if err != nil {
		t.Fatalf("close --force --suggest-next: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Closed: #2")
	// #3 depends on #2 only, so it becomes ready; #1 is open but unrelated.
	wantContains(t, "stdout", stdout, "Unblocked: #3 Grandchild")
}

func TestDoneCmdSuggestNextAndClaimNext(t *testing.T) {
	r := newCLIRepo(t)
	closeSuggestFixture(t, r)

	stdout, stderr, err := r.run(t, "done", "1", "--claim-next")
	if err != nil {
		t.Fatalf("done --claim-next: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Claimed: #2 Left")
	wantContains(t, "stdout", stdout, "Unblocked: #3 Right")

	if got := r.load(t, 2).Status; got != issue.StatusInProgress {
		t.Errorf("#2 status = %q, want in-progress", got)
	}
}

func TestDoneCmdSuggestNext(t *testing.T) {
	r := newCLIRepo(t)
	closeSuggestFixture(t, r)

	stdout, stderr, err := r.run(t, "done", "1", "--suggest-next")
	if err != nil {
		t.Fatalf("done --suggest-next: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Unblocked: #2 Left")
	if got := r.load(t, 2).Status; got != issue.StatusOpen {
		t.Errorf("#2 status = %q, want open", got)
	}
}

func TestDoneCmdSuggestNextSilentWhenNothingUnblocked(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Lonely", "open", "high", nil, nil))

	stdout, stderr, err := r.run(t, "done", "1", "--suggest-next")
	if err != nil {
		t.Fatalf("done --suggest-next: %v (stderr: %q)", err, stderr)
	}
	if want := "Done: #1 Lonely\n"; stdout != want {
		t.Errorf("stdout = %q, want only the done line", stdout)
	}
}

func TestDoneCmdClaimNextStagesClaimedIssue(t *testing.T) {
	r := newCLIRepo(t)
	r.enableAutoStage(t)
	r.seed(t, nextTestIssue(1, "Root", "open", "high", nil, nil))
	r.seed(t, nextTestIssue(2, "Child", "open", "medium", nil, []int{1}))
	if out, err := exec.Command("git", "-C", r.root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}

	if _, stderr, err := r.run(t, "done", "1", "--claim-next"); err != nil {
		t.Fatalf("done --claim-next: %v (stderr: %q)", err, stderr)
	}

	staged := runGitOutput(t, r.root, "diff", "--cached", "--name-only")
	for _, want := range []string{"0001-root.md", "0002-child.md"} {
		wantContains(t, "staged", staged, want)
	}
}

func TestSuggestNextDoesNotChangeDefaultOutput(t *testing.T) {
	r := newCLIRepo(t)
	closeSuggestFixture(t, r)

	stdout, stderr, err := r.run(t, "close", "1")
	if err != nil {
		t.Fatalf("close: %v (stderr: %q)", err, stderr)
	}
	if want := "Closed: #1\n"; stdout != want {
		t.Errorf("stdout = %q, want %q: the flags must not change the default", stdout, want)
	}

	// And a plain reportUnblocked call with both flags off is a no-op.
	if err := reportUnblocked(r.issuesDir, 1, false, false, false); err != nil {
		t.Fatalf("reportUnblocked with flags off: %v", err)
	}
}

func TestReportUnblockedJSONOutputStaysUnchanged(t *testing.T) {
	r := newCLIRepo(t)
	closeSuggestFixture(t, r)

	// close has no --format flag: the suggestion lines are orthogonal to list
	// and show, whose json contracts stay unchanged with --format json.
	stdout, stderr, err := r.run(t, "close", "1", "--suggest-next")
	if err != nil {
		t.Fatalf("close --suggest-next: %v (stderr: %q)", err, stderr)
	}
	if want := "Closed: #1\nUnblocked: #2 Left\nUnblocked: #3 Right\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %s", stderr)
	}
}

func TestUnblockedSuggestionsAreOneLineEach(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Root", "open", "high", nil, nil))
	r.seed(t, nextTestIssue(2, "Left", "open", "medium", nil, []int{1}))
	r.seed(t, nextTestIssue(3, "Right", "open", "medium", nil, []int{1}))

	stdout, _, err := r.run(t, "close", "1", "--suggest-next")
	if err != nil {
		t.Fatalf("close --suggest-next: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	want := []string{"Closed: #1", "Unblocked: #2 Left", "Unblocked: #3 Right"}
	if !slices.Equal(lines, want) {
		t.Errorf("lines = %v, want %v", lines, want)
	}
}

func TestCloseSuggestNextRejectsBackwardsRelations(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, nextTestIssue(1, "Root", "open", "high", nil, nil))
	r.seed(t, nextTestIssue(2, "Child", "open", "medium", nil, nil))
	// seed writes lone relation arrays; relate is what makes them inverse.
	if _, stderr, err := r.run(t, "relate", "1", "blocks", "2"); err != nil {
		t.Fatalf("relate: %v (stderr: %q)", err, stderr)
	}

	// A close must never invent an edge: #1 closes, #2 unblocks, and the
	// stored relation is unchanged in both directions.
	if _, stderr, err := r.run(t, "close", "1", "--claim-next"); err != nil {
		t.Fatalf("close --claim-next: %v (stderr: %q)", err, stderr)
	}

	if got := r.load(t, 1).Relations.Blocks; !slices.Equal(got, []int{2}) {
		t.Errorf("#1 blocks = %v, want [2]", got)
	}
	if got := r.load(t, 2).Relations.DependsOn; !slices.Equal(got, []int{1}) {
		t.Errorf("#2 depends-on = %v, want [1]", got)
	}

	// The old file is expected to still be readable after the rewrite.
	if _, err := os.Stat(filepath.Join(r.issuesDir, "0002-child.md")); err != nil {
		t.Fatalf("stat #2: %v", err)
	}
}

func TestPostCloseSkipsDeferredCandidates(t *testing.T) {
	for _, command := range []string{"close", "done"} {
		for _, flag := range []string{"--suggest-next", "--claim-next"} {
			t.Run(command+"/"+flag, func(t *testing.T) {
				r := newCLIRepo(t)
				r.seed(t, nextTestIssue(1, "Root", "open", "high", nil, nil))
				permanent := nextTestIssue(2, "Permanent", "open", "high", nil, []int{1})
				permanent.Deferred = true
				future := nextTestIssue(3, "Future", "open", "high", nil, []int{1})
				future.DeferUntil = "9999-12-31"
				due := nextTestIssue(4, "Due", "open", "medium", nil, []int{1})
				due.DeferUntil = "2000-01-01"
				ready := nextTestIssue(5, "Ready", "open", "medium", nil, []int{1})
				for _, iss := range []*issue.Issue{permanent, future, due, ready} {
					r.seed(t, iss)
				}
				permanentBefore := readFile(t, permanent.FilePath)
				futureBefore := readFile(t, future.FilePath)
				stdout, stderr, err := r.run(t, command, "1", flag)
				if err != nil {
					t.Fatalf("%s %s: %v (%s)", command, flag, err, stderr)
				}
				wantNotContains(t, "stdout", stdout, "#2")
				wantNotContains(t, "stdout", stdout, "#3")
				wantContains(t, "stdout", stdout, "Unblocked: #5 Ready")
				wantStatus := issue.StatusOpen
				if flag == "--claim-next" {
					wantContains(t, "stdout", stdout, "Claimed: #4 Due")
					wantStatus = issue.StatusInProgress
				} else {
					wantContains(t, "stdout", stdout, "Unblocked: #4 Due")
					wantNotContains(t, "stdout", stdout, "Claimed:")
				}
				if got := r.load(t, 4).Status; got != wantStatus {
					t.Errorf("#4 status = %q, want %q", got, wantStatus)
				}
				if readFile(t, permanent.FilePath) != permanentBefore || readFile(t, future.FilePath) != futureBefore {
					t.Error("post-close flags changed a deferred issue")
				}
			})
		}
	}
}
