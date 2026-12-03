package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/steviee/git-issues/internal/issue"
)

// layerIssue builds an ordering issue for graph layering tests. Only blocks
// and depends-on carry ordering; the fixture writes both sides so the graph
// matches a checked database.
func layerIssue(id int, title, status, priority string, blocks, dependsOn []int) *issue.Issue {
	return &issue.Issue{
		ID:       id,
		Title:    title,
		Status:   status,
		Priority: priority,
		Labels:   []string{},
		Relations: issue.Relations{
			Blocks:    blocks,
			DependsOn: dependsOn,
		},
		Created: "2026-01-01",
		Updated: "2026-01-01",
	}
}

func layerFixture() []*issue.Issue {
	return []*issue.Issue{
		layerIssue(1, "Root", issue.StatusOpen, "high", []int{2}, nil),
		layerIssue(2, "Mid", issue.StatusInProgress, "medium", []int{3}, []int{1}),
		layerIssue(3, "Leaf", issue.StatusOpen, "low", nil, []int{2}),
	}
}

func layerMap(issues []*issue.Issue) map[int]*issue.Issue {
	issueMap := make(map[int]*issue.Issue, len(issues))
	for _, iss := range issues {
		issueMap[iss.ID] = iss
	}
	return issueMap
}

func TestPrintLayersChain(t *testing.T) {
	issues := layerFixture()

	var buf bytes.Buffer
	printLayers(&buf, issues, layerMap(issues), 0)

	want := "Layer 0\n  #1  Root [open, high]\n\n" +
		"Layer 1\n  #2  Mid [in-progress, medium]\n\n" +
		"Layer 2\n  #3  Leaf [open, low]\n\n"
	if got := buf.String(); got != want {
		t.Errorf("layers =\n%q\nwant\n%q", got, want)
	}
}

func TestPrintLayersDiamondJoinsInOneLayer(t *testing.T) {
	// #1 blocks #2 and #3; #2 and #3 block #4. #4 must land in Layer 2, not
	// be reported once per path.
	issues := []*issue.Issue{
		layerIssue(1, "Root", issue.StatusOpen, "high", []int{2, 3}, nil),
		layerIssue(2, "Left", issue.StatusOpen, "medium", []int{4}, []int{1}),
		layerIssue(3, "Right", issue.StatusOpen, "low", []int{4}, []int{1}),
		layerIssue(4, "Join", issue.StatusOpen, "critical", nil, []int{2, 3}),
	}

	var buf bytes.Buffer
	printLayers(&buf, issues, layerMap(issues), 0)

	got := buf.String()
	// Both sit in Layer 1, ordered by priority desc: #2 medium before #3 low.
	wantContains(t, "layers", got, "Layer 1\n  #2  Left [open, medium]\n  #3  Right [open, low]")
	// Layer 2 holds the join exactly once.
	if count := strings.Count(got, "#4  Join"); count != 1 {
		t.Errorf("#4 printed %d times, want once\n%s", count, got)
	}
	if !strings.Contains(got, "Layer 2\n  #4  Join") {
		t.Errorf("layers =\n%s\nwant #4 in Layer 2", got)
	}
}

func TestPrintLayersOrderWithinLayer(t *testing.T) {
	// Both are Layer 0; priority desc means #2 (critical) before #1 (low).
	issues := []*issue.Issue{
		layerIssue(1, "Low", issue.StatusOpen, "low", nil, nil),
		layerIssue(2, "Critical", issue.StatusOpen, "critical", nil, nil),
	}

	var buf bytes.Buffer
	printLayers(&buf, issues, layerMap(issues), 0)

	got := buf.String()
	if strings.Index(got, "#2  Critical") > strings.Index(got, "#1  Low") {
		t.Errorf("layers =\n%s\nwant critical #2 before low #1", got)
	}
}

func TestPrintLayersCycleSection(t *testing.T) {
	issues := []*issue.Issue{
		layerIssue(1, "Alpha", issue.StatusOpen, "high", []int{2}, []int{2}),
		layerIssue(2, "Beta", issue.StatusOpen, "medium", []int{1}, []int{1}),
	}

	var buf bytes.Buffer
	printLayers(&buf, issues, layerMap(issues), 0)

	got := buf.String()
	if !strings.Contains(got, "Cycle: #1 #2") {
		t.Errorf("layers =\n%s\nwant a Cycle section naming both nodes", got)
	}
	if strings.Contains(got, "Layer 0") {
		t.Errorf("layers =\n%s\nwant no layer for a pure cycle", got)
	}
}

func TestPrintLayersPartialCycleKeepsFreeWork(t *testing.T) {
	// #1 is free; #2 and #3 loop. The free node still gets Layer 0 and the
	// loop is reported instead of being folded into it.
	issues := []*issue.Issue{
		layerIssue(1, "Free", issue.StatusOpen, "high", nil, nil),
		layerIssue(2, "Loop A", issue.StatusOpen, "medium", []int{3}, []int{3}),
		layerIssue(3, "Loop B", issue.StatusOpen, "low", []int{2}, []int{2}),
	}

	var buf bytes.Buffer
	printLayers(&buf, issues, layerMap(issues), 0)

	got := buf.String()
	wantContains(t, "layers", got, "Layer 0\n  #1  Free")
	wantContains(t, "layers", got, "Cycle: #2 #3")
}

func TestPrintLayersRootSubgraph(t *testing.T) {
	issues := layerFixture()
	issues = append(issues, layerIssue(4, "Lone", issue.StatusOpen, "low", nil, nil))

	var buf bytes.Buffer
	printLayers(&buf, issues, layerMap(issues), 2)

	got := buf.String()
	wantContains(t, "layers", got, "Layer 0\n  #2  Mid")
	wantContains(t, "layers", got, "Layer 1\n  #3  Leaf")
	wantNotContains(t, "layers", got, "#1")
	wantNotContains(t, "layers", got, "#4")
}

func TestPrintLayersEmpty(t *testing.T) {
	var buf bytes.Buffer
	printLayers(&buf, nil, map[int]*issue.Issue{}, 0)
	if got := buf.String(); got != "" {
		t.Errorf("layers = %q, want empty output", got)
	}
}

func TestPrintDOTStructure(t *testing.T) {
	issues := layerFixture()

	var buf bytes.Buffer
	printDOT(&buf, issues, layerMap(issues), 0)

	got := buf.String()
	for _, want := range []string{
		"digraph issues {",
		"rankdir=LR;",
		"n1 [label=\"#1 Root [open, high]\"];",
		"n1 -> n2;",
		"n2 -> n3;",
		"}\n",
	} {
		wantContains(t, "dot", got, want)
	}
	if strings.Contains(got, "n3 [label=\"#3 Leaf [open, low]\"];\nn3 [label=") {
		t.Errorf("dot =\n%s\nwant each node emitted once", got)
	}
}

func TestPrintDOTEscapesQuotesAndBackslashes(t *testing.T) {
	issues := []*issue.Issue{
		layerIssue(1, `He said "hi"\path`, issue.StatusOpen, "high", []int{2}, nil),
		layerIssue(2, "Leaf", issue.StatusOpen, "low", nil, nil),
	}

	var buf bytes.Buffer
	printDOT(&buf, issues, layerMap(issues), 0)

	got := buf.String()
	// The title must not end the label early.
	if !strings.Contains(got, `label="#1 He said \"hi\"\\path [open, high]"`) {
		t.Errorf("dot =\n%s\nwant escaped quotes and backslashes", got)
	}
}

func TestPrintDOTNoDuplicateEdges(t *testing.T) {
	issues := []*issue.Issue{
		layerIssue(1, "Root", issue.StatusOpen, "high", []int{2, 3}, nil),
		layerIssue(2, "Left", issue.StatusOpen, "medium", []int{4}, []int{1}),
		layerIssue(3, "Right", issue.StatusOpen, "low", []int{4}, []int{1}),
		layerIssue(4, "Join", issue.StatusOpen, "critical", nil, []int{2, 3}),
	}

	var buf bytes.Buffer
	printDOT(&buf, issues, layerMap(issues), 0)

	got := buf.String()
	if count := strings.Count(got, "n1 -> n2;"); count != 1 {
		t.Errorf("n1 -> n2 printed %d times, want once", count)
	}
	if count := strings.Count(got, "n2 -> n4;"); count != 1 {
		t.Errorf("n2 -> n4 printed %d times, want once", count)
	}
}

func TestPrintDOTRootSubgraph(t *testing.T) {
	issues := layerFixture()
	issues = append(issues, layerIssue(4, "Lone", issue.StatusOpen, "low", nil, nil))

	var buf bytes.Buffer
	printDOT(&buf, issues, layerMap(issues), 2)

	got := buf.String()
	wantContains(t, "dot", got, "n2 [")
	wantContains(t, "dot", got, "n2 -> n3;")
	wantNotContains(t, "dot", got, "n1 [")
	wantNotContains(t, "dot", got, "n4 [")
}

func TestPrintDOTEmpty(t *testing.T) {
	var buf bytes.Buffer
	printDOT(&buf, nil, map[int]*issue.Issue{}, 0)
	if got := buf.String(); got != "" {
		t.Errorf("dot = %q, want empty output", got)
	}
}
