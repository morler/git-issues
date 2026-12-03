package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/steviee/git-issues/internal/issue"
)

// staleTestNow is a fixed clock, so every boundary below is asserted at
// 2026-12-03 instead of depending on when the suite runs.
var staleTestNow = func() time.Time {
	return time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
}

// staleSeed writes one issue with a historical updated date. seed is used
// instead of seedRaw so Status and Labels get the CLI defaults.
func staleSeed(t *testing.T, r *cliRepo, id int, title, status, updated, closed string) {
	t.Helper()
	r.seedRaw(t, &issue.Issue{ID: id, Title: title, Status: status, Priority: "medium", Labels: []string{}, Created: updated, Updated: updated, Closed: closed})
}

// staleSeedFixture builds a repo covering every branch of the default and
// override status sets, relative to staleTestNow.
func staleSeedFixture(t *testing.T, r *cliRepo) {
	t.Helper()
	staleSeed(t, r, 1, "Forgotten", issue.StatusOpen, "2026-10-04", "")      // 60 days
	staleSeed(t, r, 2, "Boundary", issue.StatusInProgress, "2026-11-03", "") // exactly 30 days
	staleSeed(t, r, 3, "Recent", issue.StatusOpen, "2026-11-04", "")         // 29 days
	staleSeed(t, r, 4, "ClosedOld", issue.StatusClosed, "2026-10-04", "2026-10-04")
	staleSeed(t, r, 5, "WontOld", issue.StatusWontfix, "2026-10-04", "2026-10-04")
}

// staleWithClock runs stale with staleNow pinned for the duration of the call.
func staleWithClock(t *testing.T, r *cliRepo, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	original := staleNow
	staleNow = staleTestNow
	t.Cleanup(func() { staleNow = original })

	return r.run(t, args...)
}

func TestDaysIdle(t *testing.T) {
	tests := []struct {
		name    string
		updated string
		days    int
	}{
		{"same day", "2026-12-03", 0},
		{"yesterday", "2026-12-02", 1},
		{"exactly 30", "2026-11-03", 30},
		{"across a month boundary", "2026-11-30", 3},
		{"across a year boundary", "2025-12-03", 365},
		{"leap day", "2024-02-29", 1008},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := daysIdle(tt.updated, staleTestNow())
			if err != nil {
				t.Fatalf("daysIdle(%q): %v", tt.updated, err)
			}
			if got != tt.days {
				t.Errorf("daysIdle(%q) = %d, want %d", tt.updated, got, tt.days)
			}
		})
	}
}

func TestDaysIdleRejectsBadDate(t *testing.T) {
	for _, updated := range []string{"", "not-a-date", "2026-13-01", "2026-01-01T00:00:00Z"} {
		if _, err := daysIdle(updated, staleTestNow()); err == nil {
			t.Errorf("daysIdle(%q) returned nil, want error", updated)
		}
	}
}

func TestStaleCLIDefaultSetIsOpenAndInProgress(t *testing.T) {
	r := newCLIRepo(t)
	staleSeedFixture(t, r)

	stdout, stderr, err := staleWithClock(t, r, "stale")
	if err != nil {
		t.Fatalf("stale: %v (stderr: %q)", err, stderr)
	}

	// Exactly 30 days is stale; 29 days is not; closed and wontfix are excluded.
	// The default text output is a table, so assert on the ID column.
	for _, want := range []string{"0001", "0002"} {
		wantContains(t, "stdout", stdout, want)
	}
	for _, wantNot := range []string{"0003", "0004", "0005"} {
		wantNotContains(t, "stdout", stdout, wantNot)
	}
}

func TestStaleCLIOrdersOldestFirst(t *testing.T) {
	r := newCLIRepo(t)
	staleSeedFixture(t, r)

	stdout, _, err := staleWithClock(t, r, "stale", "--format", "json")
	if err != nil {
		t.Fatalf("stale --format json: %v", err)
	}

	var records []exportRecord
	if err := json.Unmarshal([]byte(stdout), &records); err != nil {
		t.Fatalf("decode stale json: %v: %s", err, stdout)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
	if records[0].ID != 1 || records[1].ID != 2 {
		t.Errorf("ids = [%d %d], want oldest first [1 2]", records[0].ID, records[1].ID)
	}
	if records[0].Updated != "2026-10-04" || records[1].Updated != "2026-11-03" {
		t.Errorf("updated = [%q %q], want ascending", records[0].Updated, records[1].Updated)
	}
}

func TestStaleCLIStatusOverridesDefaultSet(t *testing.T) {
	r := newCLIRepo(t)
	staleSeedFixture(t, r)

	stdout, _, err := staleWithClock(t, r, "stale", "--status", "closed", "--format", "json")
	if err != nil {
		t.Fatalf("stale --status closed: %v", err)
	}
	var records []exportRecord
	if err := json.Unmarshal([]byte(stdout), &records); err != nil {
		t.Fatalf("decode stale json: %v: %s", err, stdout)
	}
	if len(records) != 1 || records[0].ID != 4 {
		t.Errorf("records = %+v, want only the closed issue #4", records)
	}

	stdout, _, err = staleWithClock(t, r, "stale", "--status", "all", "--format", "json")
	if err != nil {
		t.Fatalf("stale --status all: %v", err)
	}
	if err := json.Unmarshal([]byte(stdout), &records); err != nil {
		t.Fatalf("decode stale json: %v: %s", err, stdout)
	}
	got := make([]int, len(records))
	for i, rec := range records {
		got[i] = rec.ID
	}
	if want := []int{1, 4, 5, 2}; !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func TestStaleCLIDaysThreshold(t *testing.T) {
	r := newCLIRepo(t)
	staleSeedFixture(t, r)

	// 60 days: only #1; #2 at exactly 30 is not old enough.
	stdout, _, err := staleWithClock(t, r, "stale", "--days", "60", "--format", "json")
	if err != nil {
		t.Fatalf("stale --days 60: %v", err)
	}
	var records []exportRecord
	if err := json.Unmarshal([]byte(stdout), &records); err != nil {
		t.Fatalf("decode stale json: %v: %s", err, stdout)
	}
	if len(records) != 1 || records[0].ID != 1 {
		t.Errorf("records = %+v, want only #1 at 60 days", records)
	}
}

func TestStaleCLINoMatchesIsClear(t *testing.T) {
	r := newCLIRepo(t)
	staleSeedFixture(t, r)

	stdout, stderr, err := staleWithClock(t, r, "stale", "--days", "365")
	if err != nil {
		t.Fatalf("stale --days 365: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "No stale issues found (not updated in 365+ days).")

	stdout, _, err = staleWithClock(t, r, "stale", "--days", "365", "--format", "json")
	if err != nil {
		t.Fatalf("stale --days 365 --format json: %v", err)
	}
	if strings.TrimSpace(stdout) != "[]" {
		t.Errorf("json = %q, want []", stdout)
	}
}

func TestStaleCLIEmptyRepo(t *testing.T) {
	r := newCLIRepo(t)

	stdout, stderr, err := staleWithClock(t, r, "stale")
	if err != nil {
		t.Fatalf("stale: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "No stale issues found (not updated in 30+ days).")

	stdout, _, err = staleWithClock(t, r, "stale", "--format", "json")
	if err != nil {
		t.Fatalf("stale --format json: %v", err)
	}
	if strings.TrimSpace(stdout) != "[]" {
		t.Errorf("json = %q, want []", stdout)
	}
}

func TestStaleCLIInvalidFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"zero days", []string{"stale", "--days", "0"}, "invalid --days 0, must be > 0"},
		{"negative days", []string{"stale", "--days", "-1"}, "invalid --days -1, must be > 0"},
		{"unknown status", []string{"stale", "--status", "yaml"}, "invalid status"},
		{"unknown format", []string{"stale", "--format", "yaml"}, "invalid format"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newCLIRepo(t)
			staleSeedFixture(t, r)

			_, _, err := staleWithClock(t, r, tt.args...)
			if err == nil {
				t.Fatalf("%v returned nil, want error", tt.args)
			}
			wantContains(t, "stderr", err.Error(), tt.want)
		})
	}
}

func TestStaleCLIRejectsArgs(t *testing.T) {
	r := newCLIRepo(t)

	if _, _, err := staleWithClock(t, r, "stale", "extra"); err == nil {
		t.Fatal("stale with a positional argument returned nil, want error")
	}
}

func TestStaleCLIMalformedDateIsSkipped(t *testing.T) {
	r := newCLIRepo(t)
	staleSeed(t, r, 1, "Broken", issue.StatusOpen, "2026-10-04", "")

	// Bypass validation to write a date ParseFile accepts but stale cannot parse.
	path := filepath.Join(r.issuesDir, "0002-malformed.md")
	if err := os.WriteFile(path, []byte("---\nid: 2\ntitle: Malformed\nstatus: open\npriority: medium\nlabels: []\ncreated: \"2026-01-01\"\nupdated: \"someday\"\n---\n"), 0o644); err != nil {
		t.Fatalf("write malformed issue: %v", err)
	}

	stdout, stderr, err := staleWithClock(t, r, "stale")
	if err != nil {
		t.Fatalf("stale: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "0001")
	wantNotContains(t, "stdout", stdout, "0002")
	wantContains(t, "stdout", stderr, "Warning: skipping #2")
}

func TestStaleCLIStagesNothing(t *testing.T) {
	r := newCLIRepo(t)
	r.enableAutoStage(t)
	staleSeedFixture(t, r)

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

	if _, stderr, err := staleWithClock(t, r, "stale"); err != nil {
		t.Fatalf("stale: %v (stderr: %q)", err, stderr)
	}

	for name, want := range hashes {
		data, err := os.ReadFile(filepath.Join(r.issuesDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got := string(data); got != want {
			t.Errorf("%s changed; stale must be read-only", name)
		}
	}
}
