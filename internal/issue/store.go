package issue

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func IssuesDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		candidate := filepath.Join(dir, ".issues")
		info, err := os.Stat(candidate)
		if err == nil && info.IsDir() {
			return candidate, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no .issues/ directory found (run 'issues init')")
		}
		dir = parent
	}
}

func LoadAll(issuesDir string) ([]*Issue, error) {
	issues, broken, err := LoadWithBroken(issuesDir)
	if err != nil {
		return nil, err
	}

	for _, bf := range broken {
		fmt.Fprintf(os.Stderr, "Warning: skipping issue file %s: %v\n", filepath.Base(bf.Path), bf.Err)
	}
	return issues, nil
}

// LoadWithBroken returns the parsed issues and the unparsable files of
// issuesDir from a single directory pass, without printing warnings.
func LoadWithBroken(issuesDir string) ([]*Issue, []BrokenFile, error) {
	scan, err := scanIssues(issuesDir)
	if err != nil {
		return nil, nil, err
	}
	return scan.issues, scan.broken, nil
}

// issueScan is the result of reading the issues directory once.
type issueScan struct {
	names  []string     // issue file names that match the naming convention
	issues []*Issue     // successfully parsed issues, in directory order
	broken []BrokenFile // files that failed to parse, in directory order
}

// scanIssues reads issuesDir and parses every issue file, separating readable
// issues from parse failures. Callers decide how to report the latter.
func scanIssues(issuesDir string) (issueScan, error) {
	entries, err := os.ReadDir(issuesDir)
	if err != nil {
		return issueScan{}, err
	}

	var scan issueScan
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".md") || strings.HasPrefix(name, ".") {
			continue
		}

		path := filepath.Join(issuesDir, name)
		iss, err := loadStoredFile(issuesDir, path)
		scan.names = append(scan.names, name)
		if err != nil {
			scan.broken = append(scan.broken, BrokenFile{Path: path, Err: err})
			continue
		}
		scan.issues = append(scan.issues, iss)
	}
	return scan, nil
}

// BrokenFile describes an issue file that could not be parsed.
type BrokenFile struct {
	Path string
	Err  error
}

// ErrNotFound marks a lookup for an issue ID that has no file. LoadByID wraps
// it in the user-facing message, so callers can tell a missing issue from a
// read failure with errors.Is.
var ErrNotFound = errors.New("not found")

func LoadByID(issuesDir string, id int) (*Issue, error) {
	issues, err := LoadAll(issuesDir)
	if err != nil {
		return nil, err
	}
	for _, issue := range issues {
		if issue.ID == id {
			return issue, nil
		}
	}
	return nil, fmt.Errorf("issue #%d %w", id, ErrNotFound)
}

func Save(issuesDir string, issue *Issue) error {
	issue.Updated = Today()
	return SaveRaw(issuesDir, issue)
}

// SaveRaw writes an issue without stamping updated. Import must preserve the
// exported date: overwriting it with Today() would make every subsequent
// import look newer and defeat the strictly-greater upsert rule. Validation
// still applies, so an imported record cannot bypass it.
func SaveRaw(issuesDir string, issue *Issue) error {
	if err := Validate(issue); err != nil {
		return err
	}

	data := Marshal(issue)

	if issue.FilePath == "" {
		slug := GenerateSlug(issue.Title)
		issue.FilePath = filepath.Join(issuesDir, Filename(issue.ID, slug))
	}

	return WriteStoredFile(issuesDir, issue.FilePath, data, false)
}

func Delete(issuesDir string, id int) error {
	issue, err := LoadByID(issuesDir, id)
	if err != nil {
		return err
	}
	return RemoveStoredFile(issuesDir, issue.FilePath)
}

// openStoredFile anchors I/O to the issues directory. The root can be a link,
// but only direct, regular child files are accepted as issue files.
func openStoredFile(dir, path string, allowNew bool) (*os.Root, string, error) {
	name := filepath.Base(path)
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel != name || !filepath.IsLocal(name) || name == "." {
		return nil, "", fmt.Errorf("issue file %q is outside %s", path, dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", err
	}
	info, err := root.Lstat(name)
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("issue file %q is not a regular file", path)
	}
	if err != nil && (!allowNew || !errors.Is(err, os.ErrNotExist)) {
		_ = root.Close()
		return nil, "", err
	}
	return root, name, nil
}

func loadStoredFile(dir, path string) (*Issue, error) {
	data, err := ReadStoredFile(dir, path)
	if err != nil {
		return nil, err
	}
	iss, err := Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	iss.FilePath = path
	return iss, nil
}

// ReadStoredFile reads an issue's original bytes for editing or rollback.
func ReadStoredFile(dir, path string) ([]byte, error) {
	root, name, err := openStoredFile(dir, path, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(name)
}

// WriteStoredFile writes issue bytes; exclusive requires a new file.
func WriteStoredFile(dir, path string, data []byte, exclusive bool) error {
	root, name, err := openStoredFile(dir, path, true)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if !exclusive {
		return root.WriteFile(name, data, 0o644)
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	return nil
}

// RemoveStoredFile removes a regular issue file from the issues directory.
func RemoveStoredFile(dir, path string) error {
	root, name, err := openStoredFile(dir, path, false)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return root.Remove(name)
}
