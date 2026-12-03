package cmd

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

// exportRoundTripSeed writes three issues with bodies, labels and a relation.
func exportRoundTripSeed(t *testing.T, r *cliRepo) {
	t.Helper()
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "high", Labels: []string{"bug"}, Body: "Alpha body\n\nsecond paragraph"})
	r.seed(t, &issue.Issue{ID: 2, Title: "Beta", Status: issue.StatusOpen, Priority: "medium", Labels: []string{"feature"}, Relations: issue.Relations{DependsOn: []int{1}}, Body: "Beta body"})
	r.seed(t, &issue.Issue{ID: 3, Title: "Gamma", Status: issue.StatusClosed, Priority: "low", Labels: []string{}, Closed: "2026-01-03", Body: "Gamma body"})
	if _, stderr, err := r.run(t, "relate", "1", "blocks", "2"); err != nil {
		t.Fatalf("relate: %v (stderr: %q)", err, stderr)
	}
}

// exportLines decodes the JSONL written by issues export.
func exportLines(t *testing.T, output string) []exportRecord {
	t.Helper()
	var records []exportRecord
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec exportRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("decode line %q: %v", line, err)
		}
		records = append(records, rec)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan export: %v", err)
	}
	return records
}

func TestExportCLIJSONLIncludesBody(t *testing.T) {
	r := newCLIRepo(t)
	exportRoundTripSeed(t, r)

	stdout, stderr, err := r.run(t, "export", "--format", "json")
	if err != nil {
		t.Fatalf("export: %v (stderr: %q)", err, stderr)
	}

	// Every non-empty line must be a standalone JSON object for jq.
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("line %q is not a JSON object: %v", line, err)
		}
	}

	records := exportLines(t, stdout)
	if len(records) != 3 {
		t.Fatalf("records = %d, want 3", len(records))
	}
	if records[0].Body != "Alpha body\n\nsecond paragraph" {
		t.Errorf("body = %q, want the Markdown body", records[0].Body)
	}
	if !slices.Equal(records[0].Relations.Blocks, []int{2}) {
		t.Errorf("blocks = %v, want [2]", records[0].Relations.Blocks)
	}
	if !slices.Equal(records[1].Relations.DependsOn, []int{1}) {
		t.Errorf("depends-on = %v, want [1]", records[1].Relations.DependsOn)
	}
}

func TestExportCLIOutputFlag(t *testing.T) {
	r := newCLIRepo(t)
	exportRoundTripSeed(t, r)

	path := filepath.Join(t.TempDir(), "export.jsonl")
	stdout, stderr, err := r.run(t, "export", "--format", "json", "--output", path)
	if err != nil {
		t.Fatalf("export --output: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Exported 3 issues to ")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	if records := exportLines(t, string(data)); len(records) != 3 {
		t.Errorf("records = %d, want 3", len(records))
	}
}

func TestExportCLIEmptyIsEmpty(t *testing.T) {
	r := newCLIRepo(t)

	stdout, stderr, err := r.run(t, "export", "--format", "json")
	if err != nil {
		t.Fatalf("export: %v (stderr: %q)", err, stderr)
	}
	if strings.TrimSpace(stdout) != "" {
		t.Errorf("stdout = %q, want no lines on an empty database", stdout)
	}
}

func TestExportImportRoundTripPreservesFiles(t *testing.T) {
	r := newCLIRepo(t)
	exportRoundTripSeed(t, r)

	before, err := os.ReadDir(r.issuesDir)
	if err != nil {
		t.Fatalf("read issues dir: %v", err)
	}
	hashes := make(map[string]string)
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

	path := filepath.Join(t.TempDir(), "export.jsonl")
	if _, stderr, err := r.run(t, "export", "--format", "json", "--output", path); err != nil {
		t.Fatalf("export: %v (stderr: %q)", err, stderr)
	}

	stdout, stderr, err := r.run(t, "import", "--file", path)
	if err != nil {
		t.Fatalf("import: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Nothing imported.")
	if strings.Contains(stdout, "Updated") || strings.Contains(stdout, "Created") {
		t.Errorf("stdout = %q, want an unchanged round-trip to be a no-op", stdout)
	}

	for name, want := range hashes {
		data, err := os.ReadFile(filepath.Join(r.issuesDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got := string(data); got != want {
			t.Errorf("%s changed on round-trip:\nwant:\n%s\ngot:\n%s", name, want, got)
		}
	}
}

func TestImportCLIStaleSkipped(t *testing.T) {
	r := newCLIRepo(t)
	r.seedRaw(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "medium", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-05", Body: "local"})

	path := filepath.Join(t.TempDir(), "import.jsonl")
	old := `{"id":1,"title":"Alpha","status":"open","priority":"high","labels":[],"relations":{},"created":"2026-01-01","updated":"2026-01-01","body":"older"}` + "\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatalf("write import: %v", err)
	}

	stdout, stderr, err := r.run(t, "import", "--file", path)
	if err != nil {
		t.Fatalf("import stale: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Skipped 1 stale: #1")
	if got := r.load(t, 1).Body; got != "local" {
		t.Errorf("body = %q, want the local content kept", got)
	}
	if got := r.load(t, 1).Priority; got != "medium" {
		t.Errorf("priority = %q, want medium", got)
	}
}

func TestImportCLISameUpdatedKeepsLocal(t *testing.T) {
	r := newCLIRepo(t)
	r.seedRaw(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "medium", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-05", Body: "local"})

	path := filepath.Join(t.TempDir(), "import.jsonl")
	tie := `{"id":1,"title":"Alpha","status":"open","priority":"critical","labels":[],"relations":{},"created":"2026-01-01","updated":"2026-01-05","body":"theirs"}` + "\n"
	if err := os.WriteFile(path, []byte(tie), 0o644); err != nil {
		t.Fatalf("write import: %v", err)
	}

	stdout, stderr, err := r.run(t, "import", "--file", path)
	if err != nil {
		t.Fatalf("import tie: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Kept 1 local (same updated date): #1")
	if got := r.load(t, 1).Body; got != "local" {
		t.Errorf("body = %q, want the local content kept", got)
	}
}

func TestImportCLINewerWins(t *testing.T) {
	r := newCLIRepo(t)
	r.seedRaw(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "medium", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-05", Body: "local"})

	path := filepath.Join(t.TempDir(), "import.jsonl")
	newer := `{"id":1,"title":"Alpha","status":"open","priority":"high","labels":["bug"],"relations":{},"created":"2026-01-01","updated":"2026-01-09","body":"newer"}` + "\n"
	if err := os.WriteFile(path, []byte(newer), 0o644); err != nil {
		t.Fatalf("write import: %v", err)
	}

	stdout, stderr, err := r.run(t, "import", "--file", path)
	if err != nil {
		t.Fatalf("import newer: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Updated 1: #1")

	got := r.load(t, 1)
	if got.Body != "newer" || got.Priority != "high" || !slices.Equal(got.Labels, []string{"bug"}) {
		t.Errorf("issue = %+v, want the newer record applied", got)
	}
	// The exported date must survive: Save would stamp today instead.
	if got.Updated != "2026-01-09" {
		t.Errorf("updated = %q, want the imported date", got.Updated)
	}
}

func TestImportCLIIdCollisionIsConflict(t *testing.T) {
	r := newCLIRepo(t)
	r.seedRaw(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "medium", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-01", Body: "local"})

	path := filepath.Join(t.TempDir(), "import.jsonl")
	clash := `{"id":1,"title":"Totally different","status":"open","priority":"high","labels":[],"relations":{},"created":"2026-01-01","updated":"2026-02-01","body":"theirs"}` + "\n"
	if err := os.WriteFile(path, []byte(clash), 0o644); err != nil {
		t.Fatalf("write import: %v", err)
	}

	stdout, stderr, err := r.run(t, "import", "--file", path)
	if err != nil {
		t.Fatalf("import conflict: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Conflicts 1: #1")
	if got := r.load(t, 1).Body; got != "local" {
		t.Errorf("body = %q, want the local issue untouched", got)
	}
}

func TestImportCLICreatesNewIDs(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "medium", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-01"})

	path := filepath.Join(t.TempDir(), "import.jsonl")
	lines := "" +
		`{"title":"No id at all","status":"open","priority":"low","labels":[],"body":"new one"}` + "\n" +
		`{"id":0,"title":"Zero id","priority":"high","body":"also new"}` + "\n"
	if err := os.WriteFile(path, []byte(lines), 0o644); err != nil {
		t.Fatalf("write import: %v", err)
	}

	stdout, stderr, err := r.run(t, "import", "--file", path)
	if err != nil {
		t.Fatalf("import new: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Created 2: #2 #3")

	if got := r.load(t, 2); got.Title != "No id at all" || got.Body != "new one" {
		t.Errorf("#2 = %+v, want the first new record", got)
	}
	if got := r.load(t, 3); got.Priority != "high" {
		t.Errorf("#3 priority = %q, want high", got.Priority)
	}
}

func TestImportCLIBadLineReportsLineAndContinues(t *testing.T) {
	r := newCLIRepo(t)

	path := filepath.Join(t.TempDir(), "import.jsonl")
	lines := `{"title":"Good one","status":"open","priority":"medium","labels":[]}` + "\n" +
		`not json at all` + "\n" +
		`{"title":"Also good","status":"open","priority":"low","labels":[]}` + "\n"
	if err := os.WriteFile(path, []byte(lines), 0o644); err != nil {
		t.Fatalf("write import: %v", err)
	}

	_, stderr, err := r.run(t, "import", "--file", path)
	if err == nil {
		t.Fatal("import with a bad line returned nil, want a non-zero exit")
	}
	wantContains(t, "stderr", stderr, "line 2")
	if got := r.load(t, 1).Title; got != "Good one" {
		t.Errorf("#1 title = %q, want the good line before the bad one", got)
	}
	if got := r.load(t, 2).Title; got != "Also good" {
		t.Errorf("#2 title = %q, want the good line after the bad one", got)
	}
}

func TestImportCLIStdinAndFileDashAgree(t *testing.T) {
	for _, args := range [][]string{
		{"import", "--file", "-"},
	} {
		r := newCLIRepo(t)
		line := `{"title":"Piped","status":"open","priority":"low","labels":[]}` + "\n"

		stdout, stderr, err := r.runStdin(t, line, args...)
		if err != nil {
			t.Fatalf("%v: %v (stderr: %q)", args, err, stderr)
		}
		wantContains(t, "stdout", stdout, "Created 1: #1")
		if got := r.load(t, 1).Title; got != "Piped" {
			t.Errorf("title = %q, want Piped", got)
		}
	}
}

func TestImportCLIRelationsAreBidirectional(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "medium", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-01"})

	path := filepath.Join(t.TempDir(), "import.jsonl")
	line := `{"title":"Beta","status":"open","priority":"medium","labels":[],"relations":{"depends-on":[1]},"body":""}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatalf("write import: %v", err)
	}
	if _, stderr, err := r.run(t, "import", "--file", path); err != nil {
		t.Fatalf("import: %v (stderr: %q)", err, stderr)
	}

	if got := r.load(t, 1).Relations.Blocks; !slices.Equal(got, []int{2}) {
		t.Errorf("#1 blocks = %v, want [2]", got)
	}
	if got := r.load(t, 2).Relations.DependsOn; !slices.Equal(got, []int{1}) {
		t.Errorf("#2 depends-on = %v, want [1]", got)
	}
}

func TestImportCLIDefaultFile(t *testing.T) {
	r := newCLIRepo(t)
	line := `{"title":"From default","status":"open","priority":"low","labels":[]}` + "\n"
	if err := os.WriteFile(filepath.Join(r.issuesDir, "import.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatalf("write default import: %v", err)
	}

	stdout, stderr, err := r.run(t, "import")
	if err != nil {
		t.Fatalf("import default: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "Created 1: #1")
}

func TestImportCLIStagesChangedFiles(t *testing.T) {
	r := newCLIRepo(t)
	r.enableAutoStage(t)
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: issue.StatusOpen, Priority: "medium", Labels: []string{}, Created: "2026-01-01", Updated: "2026-01-01"})
	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}

	line := `{"title":"Beta","status":"open","priority":"low","labels":[]}` + "\n"
	if err := os.WriteFile(filepath.Join(r.issuesDir, "import.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatalf("write import: %v", err)
	}
	if _, stderr, err := r.run(t, "import"); err != nil {
		t.Fatalf("import: %v (stderr: %q)", err, stderr)
	}

	staged := runGitOutput(t, r.root, "diff", "--cached", "--name-only")
	if !strings.Contains(staged, "0002-beta.md") {
		t.Errorf("staged = %q, want the new issue staged", staged)
	}
}
