package issue

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// idFreeTestIssue builds a minimal valid issue for EnsureIDFree tests.
func idFreeTestIssue(id int, title string) *Issue {
	return &Issue{ID: id, Title: title, Status: StatusOpen, Priority: "medium", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-01"}
}

func TestEnsureIDFree(t *testing.T) {
	dir := t.TempDir()
	if err := SaveRaw(dir, idFreeTestIssue(3, "Three")); err != nil {
		t.Fatalf("seed #3: %v", err)
	}
	if err := SaveRaw(dir, idFreeTestIssue(5, "Five")); err != nil {
		t.Fatalf("seed #5: %v", err)
	}

	tests := []struct {
		name string
		id   int
		want string
	}{
		{"free id", 4, ""},
		{"free id past the max", 9, ""},
		{"occupied id", 3, "refusing to create #3: ID already in use"},
		{"occupied id at the max", 5, "refusing to create #5: ID already in use"},
		{"zero", 0, "invalid issue ID: 0"},
		{"negative", -1, "invalid issue ID: -1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := EnsureIDFree(dir, tt.id)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("EnsureIDFree(%d): %v", tt.id, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("EnsureIDFree(%d) returned nil, want error", tt.id)
			}
			wantContains(t, "error", err.Error(), tt.want)
		})
	}
}

// TestEnsureIDFreeSeesCorruptedFile covers the fallback source of truth: a
// file that fails to parse still reserves its ID, so a hand-written
// defer-until typo cannot hand the same number out twice.
func TestEnsureIDFreeSeesCorruptedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, Filename(4, "broken"))
	if err := os.WriteFile(path, []byte("not an issue file\n"), 0o644); err != nil {
		t.Fatalf("write broken file: %v", err)
	}

	if err := EnsureIDFree(dir, 4); err == nil {
		t.Fatal("EnsureIDFree(4) with a broken file returned nil, want error")
	} else {
		wantContains(t, "error", err.Error(), "refusing to create #4: ID already in use")
	}
}

func TestEnsureIDFreeEmptyDir(t *testing.T) {
	dir := t.TempDir()

	if err := EnsureIDFree(dir, 1); err != nil {
		t.Errorf("EnsureIDFree(1) on an empty dir: %v", err)
	}

	// A missing issues dir is a real read failure, not a free ID.
	if err := EnsureIDFree(filepath.Join(dir, "missing"), 1); err == nil {
		t.Fatal("EnsureIDFree on a missing dir returned nil, want error")
	} else if errors.Is(err, ErrNotFound) {
		t.Errorf("EnsureIDFree wrapped ErrNotFound, want the read failure: %v", err)
	}
}

func wantContains(t *testing.T, what, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%s = %q, want it to contain %q", what, got, want)
	}
}
