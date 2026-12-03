package issue

import (
	"testing"
	"time"
)

// deferTestNow is a fixed clock so every boundary below is asserted at
// 2026-12-03 local midnight instead of depending on when the suite runs.
var deferTestNow = time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)

func TestDeferredOn(t *testing.T) {
	tests := []struct {
		name string
		iss  *Issue
		want bool
	}{
		{"no defer fields", &Issue{}, false},
		{"permanent", &Issue{Deferred: true}, true},
		{"future date", &Issue{DeferUntil: "2026-12-04"}, true},
		{"exactly today is due", &Issue{DeferUntil: "2026-12-03"}, false},
		{"yesterday is due", &Issue{DeferUntil: "2026-12-02"}, false},
		{"malformed stays visible", &Issue{DeferUntil: "someday"}, false},
		{"malformed with permanent flag", &Issue{Deferred: true, DeferUntil: "someday"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DeferredOn(tt.iss, deferTestNow); got != tt.want {
				t.Errorf("DeferredOn(%+v) = %v, want %v", tt.iss, got, tt.want)
			}
		})
	}
}

func TestParseDeferUntil(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"absolute", "2026-12-24", "2026-12-24"},
		{"tomorrow", "tomorrow", "2026-12-04"},
		{"days", "+1d", "2026-12-04"},
		{"weeks", "+2w", "2026-12-17"},
		{"across a month boundary", "+30d", "2027-01-02"},
		{"across a year boundary", "+31d", "2027-01-03"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseDeferUntil(tt.value, deferTestNow)
			if err != nil {
				t.Fatalf("ParseDeferUntil(%q): %v", tt.value, err)
			}
			if got != tt.want {
				t.Errorf("ParseDeferUntil(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestParseDeferUntilRejectsBadValues(t *testing.T) {
	for _, value := range []string{"someday", "+0d", "+0w", "-1d", "+1h", "2026-13-01", "2026-12-03T00:00:00Z", ""} {
		if _, err := ParseDeferUntil(value, deferTestNow); err == nil {
			t.Errorf("ParseDeferUntil(%q) returned nil, want error", value)
		}
	}
}

func TestValidateRejectsBadDeferUntil(t *testing.T) {
	iss := &Issue{ID: 1, Title: "Alpha", Status: StatusOpen, Priority: "medium", Created: "2026-01-01", DeferUntil: "someday"}
	if err := Validate(iss); err == nil {
		t.Fatal("Validate with a malformed defer-until returned nil, want error")
	}

	// Existing files carry no defer fields and must keep validating.
	iss.DeferUntil = ""
	if err := Validate(iss); err != nil {
		t.Errorf("Validate without defer-until: %v", err)
	}
}

// TestDeferFieldsAreOptionalInParse covers the no-migration requirement: a
// file without the new keys parses and marshals byte-identically.
func TestDeferFieldsAreOptionalInParse(t *testing.T) {
	doc := "---\nid: 1\ntitle: Alpha\nstatus: open\npriority: medium\nlabels: []\ncreated: \"2026-01-01\"\nupdated: \"2026-01-01\"\n---\n\nbody\n"

	iss, err := Parse(doc)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if iss.Deferred || iss.DeferUntil != "" {
		t.Errorf("Deferred/DeferUntil = %v/%q, want false/empty", iss.Deferred, iss.DeferUntil)
	}
	if got := string(Marshal(iss)); got != doc {
		t.Errorf("Marshal = %q, want the original file unchanged", got)
	}
}
