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

func TestImportCLIReplacesRelations(t *testing.T) {
	for _, relation := range validRelations {
		t.Run(relation, func(t *testing.T) {
			r := newCLIRepo(t)
			source := importRelationFixture(1, "Source")
			old := importRelationFixture(2, "Old target")
			newTarget := importRelationFixture(3, "New target")
			inverse := issue.Inverse(relation)
			issue.AddToSlice(source, relation, 2)
			issue.AddToSlice(old, inverse, 1)
			for _, iss := range []*issue.Issue{source, old, newTarget} {
				r.seedRaw(t, iss)
			}
			issue.RemoveFromSlice(source, relation, 2)
			issue.AddToSlice(source, relation, 3)
			source.Updated = "2026-01-09"
			stdout, stderr, err := importRelationRecords(t, r, toExportRecord(source))
			if err != nil {
				t.Fatalf("import: %v (%s)", err, stderr)
			}
			wantContains(t, "stdout", stdout, "Updated 1: #1")
			if got := r.load(t, 2); len(getRelSlice(got, inverse)) != 0 || got.Updated != old.Updated {
				t.Errorf("old target = %+v, want inverse removed and date unchanged", got)
			}
			if got := r.load(t, 3); !slices.Equal(getRelSlice(got, inverse), []int{1}) || got.Updated != newTarget.Updated {
				t.Errorf("new target = %+v, want inverse added and date unchanged", got)
			}
			if stdout, stderr, code := runCLISubprocess(t, r.root, "check"); code != 0 || stderr != "" {
				t.Errorf("check: exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
		})
	}
}

func TestImportCLIRejectsInvalidRelationsAndContinues(t *testing.T) {
	for _, tc := range []struct {
		name     string
		relation string
		target   int
		want     string
	}{
		{"self", issue.RelationDuplicates, 1, "cannot relate issue #1 to itself"},
		{"cycle", issue.RelationDependsOn, 2, "cycle #1 -> #2 -> #1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newCLIRepo(t)
			source := importRelationFixture(1, "Source")
			target := importRelationFixture(2, "Target")
			issue.AddToSlice(source, issue.RelationBlocks, 2)
			issue.AddToSlice(target, issue.RelationDependsOn, 1)
			r.seedRaw(t, source)
			r.seedRaw(t, target)
			source.Updated = "2026-01-09"
			issue.AddToSlice(source, tc.relation, tc.target)
			assertFailedImportUnchanged(t, r, toExportRecord(source), tc.want, source.FilePath, target.FilePath)
		})
	}
}

func TestImportCLICanReverseDependencyInOneRecord(t *testing.T) {
	r := newCLIRepo(t)
	source := importRelationFixture(1, "Source")
	target := importRelationFixture(2, "Target")
	issue.AddToSlice(source, issue.RelationBlocks, 2)
	issue.AddToSlice(target, issue.RelationDependsOn, 1)
	r.seedRaw(t, source)
	r.seedRaw(t, target)
	source.Updated = "2026-01-09"
	source.Relations = issue.Relations{DependsOn: []int{2}}
	if _, stderr, err := importRelationRecords(t, r, toExportRecord(source)); err != nil {
		t.Fatalf("import: %v (%s)", err, stderr)
	}
	if got := r.load(t, 2).Relations; len(got.DependsOn) != 0 || !slices.Equal(got.Blocks, []int{1}) {
		t.Errorf("target relations = %+v, want only blocks #1", got)
	}
}

func TestImportCLIRollsBackAfterTargetWriteFails(t *testing.T) {
	for _, existing := range []bool{true, false} {
		name := "create"
		if existing {
			name = "update"
		}
		t.Run(name, func(t *testing.T) {
			r := newCLIRepo(t)
			first := r.seedRaw(t, importRelationFixture(1, "First target"))
			last := r.seedRaw(t, importRelationFixture(2, "Read-only target"))
			workflowTestFreezeFile(t, last.FilePath)
			source := importRelationFixture(3, "Source")
			paths := []string{first.FilePath, last.FilePath}
			if existing {
				r.seedRaw(t, source)
				paths = append(paths, source.FilePath)
			}
			source.Updated = "2026-01-09"
			source.Relations.RelatedTo = []int{1, 2}
			assertFailedImportUnchanged(t, r, toExportRecord(source), "permission denied", paths...)
			if !existing {
				if _, err := os.Stat(filepath.Join(r.issuesDir, "0003-source.md")); !os.IsNotExist(err) {
					t.Errorf("failed import left a source file: %v", err)
				}
			}
		})
	}
}

func importRelationFixture(id int, title string) *issue.Issue {
	return &issue.Issue{ID: id, Title: title, Status: issue.StatusOpen, Priority: "medium", Created: "2026-01-01", Updated: "2026-01-05"}
}

func importRelationRecords(t *testing.T, r *cliRepo, records ...exportRecord) (string, string, error) {
	t.Helper()
	var input strings.Builder
	enc := json.NewEncoder(&input)
	for _, rec := range records {
		if err := enc.Encode(rec); err != nil {
			t.Fatal(err)
		}
	}
	return r.runStdin(t, input.String(), "import", "--file", "-")
}

func assertFailedImportUnchanged(t *testing.T, r *cliRepo, rec exportRecord, want string, paths ...string) {
	t.Helper()
	runGitOutput(t, r.root, "init", "-q")
	r.enableAutoStage(t)
	runGitOutput(t, r.root, "add", ".issues")
	indexBefore := runGitOutput(t, r.root, "ls-files", "--stage")
	before := make(map[string]string, len(paths))
	for _, path := range paths {
		before[path] = readFile(t, path)
	}
	stdout, stderr, err := importRelationRecords(t, r, rec, exportRecord{Title: "Later"})
	if err == nil {
		t.Fatal("expected an import error")
	}
	wantContains(t, "stderr", stderr, "line 1:")
	wantContains(t, "stderr", stderr, want)
	wantContains(t, "stdout", stdout, "Created 1:")
	wantNotContains(t, "stdout", stdout, "Updated")
	for path, original := range before {
		if got := readFile(t, path); got != original {
			t.Errorf("%s changed after the failed record", path)
		}
	}
	indexAfter := runGitOutput(t, r.root, "ls-files", "--stage")
	var unchanged []string
	for line := range strings.SplitSeq(indexAfter, "\n") {
		if !strings.HasSuffix(line, "-later.md") {
			unchanged = append(unchanged, line)
		}
	}
	if strings.Join(unchanged, "\n") != indexBefore {
		t.Errorf("index changed outside the successful record:\nbefore %s\nafter %s", indexBefore, indexAfter)
	}
}

func TestImportCLIPreservesExplicitIDsAndRelations(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		name := "blocker first"
		if reverse {
			name = "dependent first"
		}
		t.Run(name, func(t *testing.T) {
			r := newCLIRepo(t)
			r.seedRaw(t, importRelationFixture(1, "Local"))
			blocker := importRelationFixture(42, "Blocker")
			dependent := importRelationFixture(7, "Dependent")
			blocker.Relations.Blocks = []int{7}
			dependent.Relations.DependsOn = []int{42}
			records := []exportRecord{toExportRecord(blocker), toExportRecord(dependent)}
			if reverse {
				slices.Reverse(records)
			}
			records = append(records, exportRecord{Title: "Automatic"})
			stdout, stderr, err := importRelationRecords(t, r, records...)
			if err != nil {
				t.Fatalf("import: %v (%s)", err, stderr)
			}
			wantContains(t, "stdout", stdout, "Created 3:")
			if got := r.load(t, 42); got.Title != "Blocker" || !slices.Equal(got.Relations.Blocks, []int{7}) {
				t.Errorf("#42 = %+v, want blocker of #7", got)
			}
			if got := r.load(t, 7); got.Title != "Dependent" || !slices.Equal(got.Relations.DependsOn, []int{42}) {
				t.Errorf("#7 = %+v, want dependent of #42", got)
			}
			if got := r.load(t, 43).Title; got != "Automatic" {
				t.Errorf("#43 title = %q, want Automatic", got)
			}
			if stdout, stderr, code := runCLISubprocess(t, r.root, "check"); code != 0 {
				t.Errorf("check: exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
		})
	}
}

func TestImportCLIRejectsIDReservedByBrokenFile(t *testing.T) {
	r := newCLIRepo(t)
	path := filepath.Join(r.issuesDir, "0042-broken.md")
	const broken = "not an issue"
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err := importRelationRecords(t, r, exportRecord{ID: 42, Title: "Reserved"}, exportRecord{Title: "Automatic"})
	if err == nil {
		t.Fatal("import accepted a reserved ID")
	}
	wantContains(t, "stderr", stderr, "line 1: refusing to create #42: ID already in use")
	wantContains(t, "stdout", stdout, "Created 1: #43")
	if got := readFile(t, path); got != broken {
		t.Errorf("broken file changed: %q", got)
	}
}

func TestExportImportRoundTripsDeferral(t *testing.T) {
	source := newCLIRepo(t)
	permanent := importRelationFixture(1, "Permanent")
	permanent.Deferred = true
	permanent.Labels = []string{"bug"}
	future := importRelationFixture(2, "Future")
	future.DeferUntil = "9999-12-31"
	expired := importRelationFixture(3, "Expired")
	expired.DeferUntil = "2000-01-01"
	fixtures := []*issue.Issue{permanent, future, expired}
	for _, iss := range fixtures {
		source.seedRaw(t, iss)
	}
	filtered, stderr, err := source.run(t, "export", "--label", "bug")
	if err != nil {
		t.Fatalf("filtered export: %v (%s)", err, stderr)
	}
	if records := exportLines(t, filtered); len(records) != 1 || records[0].ID != 1 {
		t.Fatalf("filtered records = %+v, want only #1", records)
	}
	stdout, stderr, err := source.run(t, "export")
	if err != nil {
		t.Fatalf("export: %v (%s)", err, stderr)
	}
	if records := exportLines(t, stdout); len(records) != len(fixtures) {
		t.Fatalf("exported %d records, want %d", len(records), len(fixtures))
	}

	target := newCLIRepo(t)
	if _, stderr, err := target.runStdin(t, stdout, "import", "--file", "-"); err != nil {
		t.Fatalf("import: %v (%s)", err, stderr)
	}
	for _, want := range fixtures {
		got := target.load(t, want.ID)
		if got.Deferred != want.Deferred || got.DeferUntil != want.DeferUntil {
			t.Errorf("#%d deferral = %v/%q, want %v/%q", got.ID, got.Deferred, got.DeferUntil, want.Deferred, want.DeferUntil)
		}
	}
	if got, _, err := target.run(t, "list", "--format", "ids"); err != nil || strings.TrimSpace(got) != "3" {
		t.Errorf("list = %q, %v; want only the expired issue", got, err)
	}
	if got, _, err := target.run(t, "next"); err != nil || !strings.HasPrefix(got, "3 ") {
		t.Errorf("next = %q, %v; want #3", got, err)
	}
}

func TestImportCLIDeferralUpdateCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name       string
		updated    string
		deferred   *bool
		deferUntil *string
		wantDate   string
		wantReport string
	}{
		{"legacy preserves local", "2026-01-09", nil, nil, "9999-12-31", "Updated 1: #1"},
		{"explicit clear", "2026-01-09", new(false), new(""), "", "Updated 1: #1"},
		{"same date keeps local", "2026-01-05", new(false), new(""), "9999-12-31", "Kept 1 local (same updated date): #1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newCLIRepo(t)
			local := importRelationFixture(1, "Deferred")
			local.DeferUntil = "9999-12-31"
			r.seedRaw(t, local)
			rec := toExportRecord(local)
			rec.Updated, rec.Deferred, rec.DeferUntil = tc.updated, tc.deferred, tc.deferUntil
			stdout, stderr, err := importRelationRecords(t, r, rec)
			if err != nil {
				t.Fatalf("import: %v (%s)", err, stderr)
			}
			wantContains(t, "stdout", stdout, tc.wantReport)
			if got := r.load(t, 1); got.Deferred || got.DeferUntil != tc.wantDate || got.Updated != tc.updated {
				t.Errorf("deferral = %v/%q, updated = %q; want false/%q updated %q", got.Deferred, got.DeferUntil, got.Updated, tc.wantDate, tc.updated)
			}
		})
	}
}

func TestImportExportAndNotePreserveLongBody(t *testing.T) {
	r := newCLIRepo(t)
	body := "first\n" + strings.Repeat("x", 70_000) + "\n\nlast"
	if _, stderr, err := importRelationRecords(t, r, exportRecord{Title: "Long body", Body: body}); err != nil {
		t.Fatalf("import: %v (%s)", err, stderr)
	}
	checkExport := func(want string) {
		t.Helper()
		stdout, stderr, err := r.run(t, "export")
		if err != nil {
			t.Fatalf("export: %v (%s)", err, stderr)
		}
		var rec exportRecord
		if err := json.Unmarshal([]byte(stdout), &rec); err != nil {
			t.Fatalf("decode exported record: %v", err)
		}
		if rec.Body != want {
			t.Errorf("exported body differs: got %d bytes, want %d", len(rec.Body), len(want))
		}
	}
	checkExport(body)
	if _, stderr, err := r.run(t, "note", "1", "A new note"); err != nil {
		t.Fatalf("note: %v (%s)", err, stderr)
	}
	checkExport(body + "\n\n## Note " + issue.Today() + "\n\nA new note")
}
