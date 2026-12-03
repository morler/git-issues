package cmd

import (
	"strings"
	"testing"
)

func TestAppendNote(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		date    string
		content string
		want    string
	}{
		{
			name:    "empty body",
			body:    "",
			date:    "2026-12-03",
			content: "waiting on CI",
			want:    "## Note 2026-12-03\n\nwaiting on CI\n",
		},
		{
			name:    "body without trailing newline",
			body:    "Some description",
			date:    "2026-12-03",
			content: "waiting on CI",
			want:    "Some description\n\n## Note 2026-12-03\n\nwaiting on CI\n",
		},
		{
			name:    "body with trailing newline gets no extra blank line",
			body:    "Some description\n",
			date:    "2026-12-03",
			content: "waiting on CI",
			want:    "Some description\n\n## Note 2026-12-03\n\nwaiting on CI\n",
		},
		{
			name:    "body with several trailing newlines is normalised",
			body:    "Some description\n\n\n",
			date:    "2026-12-03",
			content: "waiting on CI",
			want:    "Some description\n\n## Note 2026-12-03\n\nwaiting on CI\n",
		},
		{
			name:    "content trailing newline is trimmed",
			body:    "",
			date:    "2026-12-03",
			content: "waiting on CI\n\n",
			want:    "## Note 2026-12-03\n\nwaiting on CI\n",
		},
		{
			name:    "same date appends after the last note of that date",
			body:    "Description\n\n## Note 2026-12-01\n\nfirst\n\n## Note 2026-12-03\n\nsecond\n",
			date:    "2026-12-03",
			content: "third",
			want:    "Description\n\n## Note 2026-12-01\n\nfirst\n\n## Note 2026-12-03\n\nsecond\n\n## Note 2026-12-03\n\nthird\n",
		},
		{
			name:    "newer date appends at the end",
			body:    "Description\n\n## Note 2026-12-03\n\nsecond\n",
			date:    "2026-12-05",
			content: "third",
			want:    "Description\n\n## Note 2026-12-03\n\nsecond\n\n## Note 2026-12-05\n\nthird\n",
		},
		{
			name:    "older date is inserted before newer notes",
			body:    "Description\n\n## Note 2026-12-03\n\nsecond\n",
			date:    "2026-12-01",
			content: "first",
			want:    "Description\n\n## Note 2026-12-01\n\nfirst\n\n## Note 2026-12-03\n\nsecond\n",
		},
		{
			name:    "human Notes heading is not reordered",
			body:    "Description\n\n## Notes\nsome prose\n",
			date:    "2026-12-03",
			content: "waiting on CI",
			want:    "Description\n\n## Notes\nsome prose\n\n## Note 2026-12-03\n\nwaiting on CI\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := appendNote(tt.body, tt.date, tt.content)
			if got != tt.want {
				t.Fatalf("appendNote() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAppendNoteKeepsExactlyOneTrailingNewline(t *testing.T) {
	got := appendNote("body\n", "2026-12-03", "note\n\n")
	if strings.HasSuffix(got, "\n\n") {
		t.Fatalf("appendNote() = %q, want exactly one trailing newline", got)
	}
}
