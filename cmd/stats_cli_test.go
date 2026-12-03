package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

// statsSeed writes five issues covering every status, several priorities and
// a dependency pair, so ready and blocked can be asserted in one load.
func statsSeed(t *testing.T, r *cliRepo) {
	t.Helper()
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "critical", Labels: []string{"bug"}})
	r.seed(t, &issue.Issue{ID: 2, Title: "Beta", Status: issue.StatusOpen, Priority: "high", Labels: []string{"bug", "auth"}, Relations: issue.Relations{DependsOn: []int{1}}})
	r.seed(t, &issue.Issue{ID: 3, Title: "Gamma", Status: issue.StatusInProgress, Priority: "medium", Labels: []string{"auth"}})
	r.seed(t, &issue.Issue{ID: 4, Title: "Delta", Status: issue.StatusClosed, Priority: "low", Labels: []string{"auth"}, Closed: "2026-01-04"})
	r.seed(t, &issue.Issue{ID: 5, Title: "Epsilon", Status: issue.StatusWontfix, Priority: "low", Labels: []string{"bug"}, Closed: "2026-01-05"})
}

// statsJSON runs stats --format json and decodes the fixed payload.
func statsJSON(t *testing.T, r *cliRepo) statsReport {
	t.Helper()
	stdout, stderr, err := r.run(t, "stats", "--format", "json")
	if err != nil {
		t.Fatalf("stats --format json: %v (stderr: %q)", err, stderr)
	}
	var report statsReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode stats json: %v: %s", err, stdout)
	}
	return report
}

func TestStatsCLIEmptyRepo(t *testing.T) {
	r := newCLIRepo(t)

	stdout, stderr, err := r.run(t, "stats")
	if err != nil {
		t.Fatalf("stats: %v (stderr: %q)", err, stderr)
	}
	for _, want := range []string{"Total: 0", "Ready:   0", "Blocked: 0"} {
		wantContains(t, "stdout", stdout, want)
	}
	if strings.Contains(stdout, "null") {
		t.Errorf("stdout = %q, want no null values", stdout)
	}

	stdout, _, err = r.run(t, "stats", "--format", "json")
	if err != nil {
		t.Fatalf("stats --format json: %v", err)
	}
	if !strings.Contains(stdout, "\"by_label\": []") {
		t.Errorf("stdout = %q, want by_label to be []", stdout)
	}
	if strings.Contains(stdout, "null") {
		t.Errorf("stdout = %q, want no null values", stdout)
	}
}

func TestStatsCLIBreakdowns(t *testing.T) {
	r := newCLIRepo(t)
	statsSeed(t, r)

	report := statsJSON(t, r)
	if report.Total != 5 {
		t.Errorf("total = %d, want 5", report.Total)
	}

	wantStatus := map[string]int{"open": 2, "in-progress": 1, "closed": 1, "wontfix": 1}
	for status, want := range wantStatus {
		if got := report.ByStatus[status]; got != want {
			t.Errorf("by_status[%s] = %d, want %d", status, got, want)
		}
	}
	if len(report.ByStatus) != 4 {
		t.Errorf("by_status = %v, want all four statuses present", report.ByStatus)
	}

	wantPriority := map[string]int{"critical": 1, "high": 1, "medium": 1, "low": 2}
	for priority, want := range wantPriority {
		if got := report.ByPriority[priority]; got != want {
			t.Errorf("by_priority[%s] = %d, want %d", priority, got, want)
		}
	}
	if len(report.ByPriority) != 4 {
		t.Errorf("by_priority = %v, want all four priorities present", report.ByPriority)
	}

	if len(report.ByLabel) != 2 {
		t.Fatalf("by_label = %v, want two labels", report.ByLabel)
	}
	if report.ByLabel[0].Label != "auth" || report.ByLabel[0].Count != 3 {
		t.Errorf("top label = %+v, want auth count 3", report.ByLabel[0])
	}
	if report.ByLabel[1].Label != "bug" || report.ByLabel[1].Count != 3 {
		t.Errorf("second label = %+v, want bug count 3", report.ByLabel[1])
	}

	// #1 is ready, #2 is blocked by #1, #3 is in progress and unblocked.
	if report.Ready != 2 {
		t.Errorf("ready = %d, want 2", report.Ready)
	}
	if report.Blocked != 1 {
		t.Errorf("blocked = %d, want 1", report.Blocked)
	}

	// Every counting status must add up to the file count.
	total := 0
	for _, count := range report.ByStatus {
		total += count
	}
	if total != report.Total {
		t.Errorf("by_status sums to %d, want total %d", total, report.Total)
	}
}

func TestStatsCLIShowsClosedRatio(t *testing.T) {
	r := newCLIRepo(t)
	statsSeed(t, r)

	stdout, stderr, err := r.run(t, "stats")
	if err != nil {
		t.Fatalf("stats: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Total: 5")
	// closed + wontfix = 2 of 5.
	wantContains(t, "stdout", stdout, "Closed: 2 (40.0%)")
	for _, label := range []string{"Status", "Priority", "Labels", "Ready:   2", "Blocked: 1"} {
		wantContains(t, "stdout", stdout, label)
	}
}

func TestStatsCLILabelLimit(t *testing.T) {
	r := newCLIRepo(t)
	statsSeed(t, r)

	stdout, _, err := r.run(t, "stats", "--format", "json", "--label-limit", "1")
	if err != nil {
		t.Fatalf("stats --label-limit 1: %v", err)
	}
	var report statsReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode stats json: %v", err)
	}
	if len(report.ByLabel) != 1 {
		t.Fatalf("by_label = %v, want exactly one entry", report.ByLabel)
	}
	if report.ByLabel[0].Count != 3 {
		t.Errorf("by_label[0] = %+v, want the most common label", report.ByLabel[0])
	}

	stdout, _, err = r.run(t, "stats", "--format", "json", "--label-limit", "0")
	if err != nil {
		t.Fatalf("stats --label-limit 0: %v", err)
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode stats json: %v", err)
	}
	if len(report.ByLabel) != 2 {
		t.Errorf("by_label = %v, want every label", report.ByLabel)
	}
}

func TestStatsCLIInvalidFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"negative limit", []string{"stats", "--label-limit", "-1"}, "invalid --label-limit"},
		{"unknown format", []string{"stats", "--format", "yaml"}, "invalid format"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newCLIRepo(t)
			_, _, err := r.run(t, tt.args...)
			if err == nil {
				t.Fatalf("%v returned nil, want error", tt.args)
			}
			wantContains(t, "error", err.Error(), tt.want)
		})
	}
}

func TestStatsCLIRejectsArgs(t *testing.T) {
	r := newCLIRepo(t)
	if _, _, err := r.run(t, "stats", "extra"); err == nil {
		t.Fatal("stats with a positional argument returned nil, want error")
	}
}
