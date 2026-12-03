package issue

import (
	"errors"
	"fmt"
)

// EnsureIDFree reports an error when id is already used by an issue file or
// only by its filename. The filename is the fallback source of truth, so a
// corrupted file still reserves its ID and must not be handed out again.
//
// It is read-only: the caller decides whether to abort or pick another ID,
// and no automatic rebase is attempted, because renumbering is a human call.
func EnsureIDFree(issuesDir string, id int) error {
	if id <= 0 {
		return fmt.Errorf("invalid issue ID: %d", id)
	}

	if _, err := LoadByID(issuesDir, id); err == nil {
		return fmt.Errorf("refusing to create #%d: ID already in use", id)
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}

	// LoadByID cannot see a file that fails to parse, so the filename is
	// checked directly; otherwise a duplicate would only surface in check.
	scan, err := scanIssues(issuesDir)
	if err != nil {
		return err
	}
	for _, name := range scan.names {
		if fileID, ok := IDFromFilename(name); ok && fileID == id {
			return fmt.Errorf("refusing to create #%d: ID already in use", id)
		}
	}

	return nil
}
