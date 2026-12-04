package cmd

import (
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

// graphLayersCLIChain seeds the locked chain fixture through the CLI repo so
// the assertions below run against the same graph the default view uses.
func graphLayersCLIChain(t *testing.T, r *cliRepo) {
	t.Helper()
	seedCheckGraphChain(t, r)
}

func TestGraphCLILayersChain(t *testing.T) {
	r := newCLIRepo(t)
	graphLayersCLIChain(t, r)

	stdout, stderr, err := r.run(t, "graph", "--layers")
	if err != nil {
		t.Fatalf("graph --layers: %v (stderr: %q)", err, stderr)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %s", stderr)
	}

	for _, want := range []string{
		"Layer 0\n  #1  Root [open, high]\n  #5  Lone [open, low]",
		"Layer 1",
		"#2  Mid [in-progress, medium]",
		"Layer 2",
		"#4  Leaf [open, critical]",
	} {
		wantContains(t, "layers", stdout, want)
	}
	if strings.Contains(stdout, "cycle detected") {
		t.Errorf("stdout = %q, want no cycle for a chain", stdout)
	}
}

func TestGraphCLILayersDiamondJoinsOnce(t *testing.T) {
	r := newCLIRepo(t)

	// 1 blocks 2 and 3; 2 and 3 block 4: the join must appear once in Layer 2.
	r.seed(t, &issue.Issue{ID: 1, Title: "Root", Status: "open", Priority: "high", Relations: issue.Relations{Blocks: []int{2, 3}}})
	r.seed(t, &issue.Issue{ID: 2, Title: "Left", Status: "open", Priority: "medium", Relations: issue.Relations{Blocks: []int{4}, DependsOn: []int{1}}})
	r.seed(t, &issue.Issue{ID: 3, Title: "Right", Status: "open", Priority: "low", Relations: issue.Relations{Blocks: []int{4}, DependsOn: []int{1}}})
	r.seed(t, &issue.Issue{ID: 4, Title: "Join", Status: "open", Priority: "critical", Relations: issue.Relations{DependsOn: []int{2, 3}}})

	stdout, stderr, err := r.run(t, "graph", "--layers")
	if err != nil {
		t.Fatalf("graph --layers: %v (stderr: %q)", err, stderr)
	}
	if got := strings.Count(stdout, "#4  Join"); got != 1 {
		t.Errorf("#4 printed %d times, want once:\n%s", got, stdout)
	}
	wantContains(t, "layers", stdout, "Layer 2\n  #4  Join [open, critical]")
}

func TestGraphCLILayersCycleReportsOnce(t *testing.T) {
	r := newCLIRepo(t)
	// Both sides written so the fixture matches a checked database.
	r.seed(t, &issue.Issue{ID: 1, Title: "Alpha", Status: "open", Priority: "high", Relations: issue.Relations{Blocks: []int{2}, DependsOn: []int{2}}})
	r.seed(t, &issue.Issue{ID: 2, Title: "Beta", Status: "open", Priority: "medium", Relations: issue.Relations{Blocks: []int{1}, DependsOn: []int{1}}})

	stdout, stderr, err := r.run(t, "graph", "--layers")
	if err != nil {
		t.Fatalf("graph --layers: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "layers", stdout, "Cycle: #1 #2")
	if got := strings.Count(stdout, "Cycle:"); got != 1 {
		t.Errorf("Cycle printed %d times, want once:\n%s", got, stdout)
	}
	if got := strings.Count(stdout, "Layer 0"); got != 0 {
		t.Errorf("Layer 0 printed %d times, want none for a pure cycle:\n%s", got, stdout)
	}
}

func TestGraphCLILayersRootSubgraph(t *testing.T) {
	r := newCLIRepo(t)
	graphLayersCLIChain(t, r)

	stdout, stderr, err := r.run(t, "graph", "--layers", "--root", "2")
	if err != nil {
		t.Fatalf("graph --layers --root 2: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "layers", stdout, "Layer 0\n  #2  Mid")
	wantContains(t, "layers", stdout, "Layer 1\n  #4  Leaf")
	for _, hidden := range []string{"#1", "#3", "#5"} {
		wantNotContains(t, "layers", stdout, hidden)
	}
}

func TestGraphCLILayersOpenOnly(t *testing.T) {
	r := newCLIRepo(t)
	graphLayersCLIChain(t, r)

	stdout, _, err := r.run(t, "graph", "--layers", "--open-only")
	if err != nil {
		t.Fatalf("graph --layers --open-only: %v", err)
	}
	wantContains(t, "layers", stdout, "#1  Root")
	wantContains(t, "layers", stdout, "#2  Mid")
	wantNotContains(t, "layers", stdout, "#3")
	wantNotContains(t, "layers", stdout, "Done")
}

func TestGraphCLILayersDotMutuallyExclusive(t *testing.T) {
	r := newCLIRepo(t)
	graphLayersCLIChain(t, r)

	stdout, stderr, err := r.run(t, "graph", "--layers", "--dot")
	if err == nil {
		t.Fatal("graph --layers --dot returned nil, want error")
	}
	wantContains(t, "error", err.Error(), "--layers and --dot are mutually exclusive")
	if stdout != "" {
		t.Errorf("unexpected stdout: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %s", stderr)
	}
}

func TestGraphCLIDotCLI(t *testing.T) {
	r := newCLIRepo(t)
	graphLayersCLIChain(t, r)

	stdout, stderr, err := r.run(t, "graph", "--dot")
	if err != nil {
		t.Fatalf("graph --dot: %v (stderr: %q)", err, stderr)
	}
	for _, want := range []string{
		"digraph issues {",
		"rankdir=LR;",
		"n1 [label=\"#1 Root [open, high]\"];",
		"n1 -> n2;",
		"n2 -> n4;",
		"}\n",
	} {
		wantContains(t, "dot", stdout, want)
	}
	if strings.Count(stdout, "{") != strings.Count(stdout, "}") {
		t.Errorf("dot braces are unbalanced:\n%s", stdout)
	}
	if got := strings.Count(stdout, "n1 -> n2;"); got != 1 {
		t.Errorf("n1 -> n2 printed %d times, want once", got)
	}
}

func TestGraphCLIDotRootSubgraph(t *testing.T) {
	r := newCLIRepo(t)
	graphLayersCLIChain(t, r)

	stdout, _, err := r.run(t, "graph", "--dot", "--root", "2")
	if err != nil {
		t.Fatalf("graph --dot --root 2: %v", err)
	}
	wantContains(t, "dot", stdout, "n2 [")
	wantContains(t, "dot", stdout, "n2 -> n4;")
	wantNotContains(t, "dot", stdout, "n1 [")
	wantNotContains(t, "dot", stdout, "n3 [")
}

func TestGraphCLILayersAndDotEmptyRepo(t *testing.T) {
	for _, args := range [][]string{{"graph", "--layers"}, {"graph", "--dot"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			r := newCLIRepo(t)

			stdout, stderr, err := r.run(t, args...)
			if err != nil {
				t.Fatalf("%v: %v (stderr: %q)", args, err, stderr)
			}
			if stdout != "" {
				t.Errorf("%v stdout = %q, want empty", args, stdout)
			}
		})
	}
}

func TestGraphLayersIgnoreCompletedPrerequisites(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, layerIssue(1, "Closed", issue.StatusClosed, "high", []int{2}, nil))
	r.seed(t, layerIssue(2, "Ready", issue.StatusOpen, "medium", nil, []int{1, 3}))
	r.seed(t, layerIssue(3, "Wontfix", issue.StatusWontfix, "high", nil, nil))

	stdout := runGraphOutput(t, r, "--layers")
	wantContains(t, "layers", stdout, "Layer 0\n  #2  Ready")
	wantContains(t, "layers", stdout, "Completed\n  #1  Closed [closed, high]\n  #3  Wontfix [wontfix, high]")
	wantNotContains(t, "layers", stdout, "Layer 1")
	stdout = runGraphOutput(t, r, "--layers", "--open-only")
	wantNotContains(t, "open-only layers", stdout, "Completed")
	stdout, stderr, err := r.run(t, "next")
	if err != nil || !strings.HasPrefix(stdout, "2 ") {
		t.Fatalf("next: want #2, got %q (%v; %s)", stdout, err, stderr)
	}
}

func TestGraphLayersAndDOTUseBothRelationSpellings(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, layerIssue(1, "Root", issue.StatusOpen, "high", []int{2}, nil))
	r.seed(t, layerIssue(2, "Middle", issue.StatusOpen, "medium", []int{3}, nil))
	r.seed(t, layerIssue(3, "Leaf", issue.StatusOpen, "low", nil, []int{2}))
	r.seed(t, layerIssue(4, "Depends only", issue.StatusOpen, "low", nil, []int{3}))
	r.seed(t, layerIssue(5, "Outside", issue.StatusOpen, "high", nil, nil))

	stdout := runGraphOutput(t, r, "--layers", "--root", "1")
	wantContains(t, "layers", stdout, "Layer 3\n  #4  Depends only")
	wantNotContains(t, "layers", stdout, "#5")
	stdout = runGraphOutput(t, r, "--dot", "--root", "1")
	for _, edge := range []string{"n1 -> n2;", "n2 -> n3;", "n3 -> n4;"} {
		if count := strings.Count(stdout, edge); count != 1 {
			t.Errorf("DOT has %d occurrences of %q, want one", count, edge)
		}
	}
	wantNotContains(t, "DOT", stdout, "#5")
	wantNotContains(t, "default tree", runGraphOutput(t, r, "--root", "1"), "#4")
}

func TestGraphLayersFindDependsOnOnlyCycle(t *testing.T) {
	r := newCLIRepo(t)
	r.seed(t, layerIssue(1, "First", issue.StatusOpen, "medium", nil, []int{2}))
	r.seed(t, layerIssue(2, "Second", issue.StatusOpen, "medium", nil, []int{1}))
	stdout := runGraphOutput(t, r, "--layers", "--root", "1")
	wantContains(t, "layers", stdout, "Cycle: #1 #2")
	wantNotContains(t, "layers", stdout, "Layer 0")
}

func runGraphOutput(t *testing.T, r *cliRepo, args ...string) string {
	t.Helper()
	stdout, stderr, err := r.run(t, append([]string{"graph"}, args...)...)
	if err != nil {
		t.Fatalf("graph %v: %v (%s)", args, err, stderr)
	}
	return stdout
}
