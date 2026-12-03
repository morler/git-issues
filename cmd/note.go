package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/steviee/git-issues/internal/config"
	"github.com/steviee/git-issues/internal/git"
	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

// noteSourceStdin means --file was given the special path that reads stdin.
const noteSourceStdin = "-"

func init() {
	noteCmd.Flags().Bool("stdin", false, "Read the note from standard input")
	noteCmd.Flags().String("file", "", "Read the note from a file (- for standard input)")
	rootCmd.AddCommand(noteCmd)
}

var noteCmd = &cobra.Command{
	Use:   "note <id> [text...]",
	Short: "Append a dated note to an issue body",
	Long: "Append a dated note to an issue body. " +
		"Input is exactly one of: positional words joined by spaces, --stdin, or " +
		"--file <path> (- reads standard input). The note is written as " +
		"\"## Note YYYY-MM-DD\" followed by a blank line and the content, " +
		"separated from the existing body by exactly one blank line. " +
		"The body is never replaced.",
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0])
		if err != nil {
			return err
		}

		fromStdin, _ := cmd.Flags().GetBool("stdin")
		file, _ := cmd.Flags().GetString("file")
		hasFile := cmd.Flags().Changed("file")

		if fromStdin && hasFile {
			return fmt.Errorf("--stdin and --file are mutually exclusive")
		}
		if (fromStdin || hasFile) && len(args) > 1 {
			return fmt.Errorf("note text and --stdin/--file are mutually exclusive")
		}

		var content string
		switch {
		case fromStdin:
			content, err = readNoteStdin()
		case hasFile:
			content, err = readNoteFile(file)
		default:
			content = strings.Join(args[1:], " ")
		}
		if err != nil {
			return err
		}

		if strings.TrimSpace(content) == "" {
			return fmt.Errorf("note content must not be empty")
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		cfg, err := config.Load(issuesDir)
		if err != nil {
			return err
		}

		iss, err := issue.LoadByID(issuesDir, id)
		if err != nil {
			// LoadByID reports a missing issue itself; anything else is a real
			// read failure and must not be disguised as "not found".
			if errors.Is(err, issue.ErrNotFound) {
				return err
			}
			return fmt.Errorf("load issue #%d: %w", id, err)
		}

		iss.Body = appendNote(iss.Body, issue.Today(), content)

		if err := issue.Save(issuesDir, iss); err != nil {
			return err
		}

		if cfg.AutoStage {
			_ = git.Stage(issuesDir, iss.FilePath)
		}

		fmt.Printf("Appended note to #%d\n", id)
		return nil
	},
}

// readNoteStdin reads the whole note from standard input. A terminal stdin
// would wait for EOF forever, so it is refused instead of hanging.
func readNoteStdin() (string, error) {
	if stdinIsTerminal() {
		return "", fmt.Errorf("--stdin requires piped input; pass the note as arguments instead")
	}
	return readAllStdin()
}

// readNoteFile reads the note from path; "-" means standard input, so
// "--file -" and "--stdin" behave identically.
func readNoteFile(path string) (string, error) {
	if path == noteSourceStdin {
		return readNoteStdin()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading note file: %w", err)
	}
	return string(data), nil
}

func readAllStdin() (string, error) {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("reading note from stdin: %w", err)
	}
	return string(data), nil
}

// appendNote adds a dated "## Note" section to body, keeping sections in
// ascending date order.
//
// issue.Save always stamps updated with today, so a note written days after an
// earlier one would otherwise land at the bottom under a newer date and read
// out of order. Same-day notes append after the last note of that date; a note
// dated between existing sections is inserted after the newest section older
// than it, so the file reads chronologically and stays stable across rewrites.
//
// The result always ends with a single newline, and exactly one blank line
// separates body from the first heading and the headings from each other.
func appendNote(body, date, content string) string {
	body = strings.TrimRight(body, "\n")
	content = strings.TrimRight(content, "\n")

	section := "## Note " + date + "\n\n" + content

	if body == "" {
		return section + "\n"
	}

	sections := splitNoteSections(body)
	insertAt := len(sections)
	for i, current := range sections {
		if current.date <= date {
			continue
		}
		insertAt = i
		break
	}

	sections = append(sections, noteSection{})
	copy(sections[insertAt+1:], sections[insertAt:])
	sections[insertAt] = noteSection{header: section}

	var out []string
	for _, s := range sections {
		if s.header != "" {
			out = append(out, s.header)
		}
	}
	return strings.Join(out, "\n\n") + "\n"
}

// noteSection is one "## Note YYYY-MM-DD" block from body. bodyText keeps the
// preamble before the first note; date is empty for that preamble.
type noteSection struct {
	date   string
	header string // the full block with heading and content, joined by two newlines
}

// splitNoteSections splits body into the preamble and its "## Note" blocks.
// Blocks are recognised by the exact heading prefix used by appendNote, so a
// free-form "## Notes" section in a human-written body is kept as part of the
// section that precedes it and is never reordered.
func splitNoteSections(body string) []noteSection {
	lines := strings.Split(body, "\n")

	type block struct {
		start int
		date  string
	}
	var blocks []block
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(trimmed, "## Note ")
		if !ok {
			continue
		}
		if _, err := time.Parse("2006-01-02", rest); err != nil {
			continue
		}
		blocks = append(blocks, block{start: i, date: rest})
	}

	if len(blocks) == 0 {
		return []noteSection{{header: body}}
	}

	sections := make([]noteSection, 0, len(blocks)+1)
	if preamble := strings.TrimRight(strings.Join(lines[:blocks[0].start], "\n"), "\n"); preamble != "" {
		sections = append(sections, noteSection{header: preamble})
	}
	for i, b := range blocks {
		end := len(lines)
		if i+1 < len(blocks) {
			end = blocks[i+1].start
		}
		text := strings.TrimRight(strings.Join(lines[b.start:end], "\n"), "\n")
		sections = append(sections, noteSection{date: b.date, header: text})
	}
	return sections
}
