package cmd

import (
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	graphCmd.Flags().Bool("open-only", false, "Show only open/in-progress issues")
	graphCmd.Flags().Int("root", 0, "Show subgraph from this issue ID")
	graphCmd.Flags().Bool("layers", false, "Show topological layers of unfinished work; completed issues are listed separately")
	graphCmd.Flags().Bool("dot", false, "Output Graphviz DOT (issues graph --dot | dot -Tsvg > graph.svg)")
	rootCmd.AddCommand(graphCmd)
}

var graphCmd = &cobra.Command{
	Use:   "graph",
	Short: "Show dependency graph",
	RunE: func(cmd *cobra.Command, args []string) error {
		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		openOnly, _ := cmd.Flags().GetBool("open-only")
		rootID, _ := cmd.Flags().GetInt("root")

		issues, err := issue.LoadAll(issuesDir)
		if err != nil {
			return err
		}

		// Build lookup
		issueMap := make(map[int]*issue.Issue)
		for _, iss := range issues {
			if openOnly && iss.Status != "open" && iss.Status != "in-progress" {
				continue
			}
			issueMap[iss.ID] = iss
		}

		layersFlag, _ := cmd.Flags().GetBool("layers")
		dotFlag, _ := cmd.Flags().GetBool("dot")
		if layersFlag && dotFlag {
			return fmt.Errorf("--layers and --dot are mutually exclusive")
		}
		if layersFlag {
			printLayers(os.Stdout, issues, issueMap, rootID)
			return nil
		}
		if dotFlag {
			printDOT(os.Stdout, issues, issueMap, rootID)
			return nil
		}

		if rootID != 0 {
			// Show subgraph from root
			path := make(map[int]bool)
			printed := make(map[int]bool)
			printNode(os.Stdout, issueMap, rootID, "", path, printed)
			return nil
		}

		// Find root nodes (not blocked by anything in the visible set)
		blockedIDs := make(map[int]bool)
		for _, iss := range issueMap {
			for _, bid := range iss.Relations.Blocks {
				if _, ok := issueMap[bid]; ok {
					blockedIDs[bid] = true
				}
			}
		}

		// Print root nodes first, tracking all printed nodes globally
		globalPrinted := make(map[int]bool)
		for _, iss := range issues {
			if _, ok := issueMap[iss.ID]; !ok {
				continue
			}
			if blockedIDs[iss.ID] || globalPrinted[iss.ID] {
				continue
			}
			printNode(os.Stdout, issueMap, iss.ID, "", make(map[int]bool), globalPrinted)
			fmt.Println()
		}

		// Print any remaining unprinted nodes (cycles or isolated)
		for _, iss := range issues {
			if _, ok := issueMap[iss.ID]; !ok {
				continue
			}
			if globalPrinted[iss.ID] {
				continue
			}
			printNode(os.Stdout, issueMap, iss.ID, "", make(map[int]bool), globalPrinted)
			fmt.Println()
		}

		return nil
	},
}

// printNode renders id and its blocks subtree. path holds the nodes on the
// current descent, so a repeated node on that path is a real cycle; printed
// holds nodes already rendered anywhere, so a second path to the same node
// (for example in a diamond DAG) is marked as already shown instead of being
// reported as a cycle.
func printNode(w io.Writer, issueMap map[int]*issue.Issue, id int, indent string, path map[int]bool, printed map[int]bool) {
	iss, ok := issueMap[id]
	if !ok {
		return
	}

	if path[id] {
		_, _ = fmt.Fprintf(w, "%sWarning: cycle detected at #%d, truncating\n", indent, id)
		return
	}
	if printed[id] {
		_, _ = fmt.Fprintf(w, "%s#%d  (already shown)\n", indent, id)
		return
	}

	path[id] = true
	printed[id] = true
	defer delete(path, id)

	_, _ = fmt.Fprintf(w, "%s#%d  %s [%s, %s]\n", indent, iss.ID, iss.Title, iss.Status, iss.Priority)

	// Show blocks relations
	var blocksInSet []int
	for _, bid := range iss.Relations.Blocks {
		if _, ok := issueMap[bid]; ok {
			blocksInSet = append(blocksInSet, bid)
		}
	}

	if len(blocksInSet) > 0 {
		_, _ = fmt.Fprintf(w, "%s└── blocks:\n", indent)
		for _, bid := range blocksInSet {
			printNode(w, issueMap, bid, indent+"    ", path, printed)
		}
	} else if indent == "" {
		_, _ = fmt.Fprintf(w, "%s    (no relations)\n", indent)
	}
}

// graphNode is one node in the visible subgraph.
type graphNode struct {
	issue *issue.Issue
}

// graphSubgraph resolves the nodes that --layers and --dot render. A rootID of
// 0 means every issue in issueMap; otherwise only the successors
// reachable from rootID through the visible dependency edges.
//
// Nodes are returned in issue order so output is deterministic without
// depending on map iteration.
func graphSubgraph(issues []*issue.Issue, issueMap map[int]*issue.Issue, rootID int, edges map[int][]int) []graphNode {
	if rootID == 0 {
		nodes := make([]graphNode, 0, len(issues))
		for _, iss := range issues {
			if _, ok := issueMap[iss.ID]; !ok {
				continue
			}
			nodes = append(nodes, graphNode{issue: iss})
		}
		return nodes
	}

	var nodes []graphNode
	seen := make(map[int]bool)
	var walk func(id int)
	walk = func(id int) {
		iss, ok := issueMap[id]
		if !ok || seen[id] {
			return
		}
		seen[id] = true
		nodes = append(nodes, graphNode{issue: iss})
		for _, bid := range edges[id] {
			walk(bid)
		}
	}
	walk(rootID)
	return nodes
}

// visibleGraphEdges combines both spellings of a dependency and omits hidden endpoints.
func visibleGraphEdges(issues []*issue.Issue, visible map[int]*issue.Issue) map[int][]int {
	edges := issue.PrecedenceEdges(issues)
	for from, targets := range edges {
		if visible[from] == nil {
			delete(edges, from)
			continue
		}
		targets = slices.DeleteFunc(targets, func(to int) bool { return visible[to] == nil })
		slices.Sort(targets)
		edges[from] = slices.Compact(targets)
	}
	return edges
}

func layerDependencies(nodes []graphNode, edges map[int][]int) (map[int]int, map[int]bool, []*issue.Issue) {
	remaining := make(map[int]bool, len(nodes))
	var completed []*issue.Issue
	for _, node := range nodes {
		iss := node.issue
		if iss.Status == issue.StatusOpen || iss.Status == issue.StatusInProgress {
			remaining[iss.ID] = true
		} else {
			completed = append(completed, iss)
		}
	}
	dependencies := make(map[int]int, len(remaining))
	for from := range remaining {
		for _, to := range edges[from] {
			if remaining[to] {
				dependencies[to]++
			}
		}
	}
	return dependencies, remaining, completed
}

// printLayers peels unfinished work in topological order. Completed issues
// remain visible but do not contribute to scheduling dependencies.
func printLayers(w io.Writer, issues []*issue.Issue, issueMap map[int]*issue.Issue, rootID int) {
	edges := visibleGraphEdges(issues, issueMap)
	nodes := graphSubgraph(issues, issueMap, rootID, edges)
	dependencies, remaining, completed := layerDependencies(nodes, edges)
	layers := peelGraphLayers(nodes, edges, dependencies, remaining)
	for index, layer := range layers {
		printGraphGroup(w, fmt.Sprintf("Layer %d", index), layer)
	}
	printGraphCycle(w, remaining)
	if len(completed) > 0 {
		sort.Slice(completed, func(i, j int) bool { return completed[i].ID < completed[j].ID })
		printGraphGroup(w, "Completed", completed)
	}
}

func peelGraphLayers(nodes []graphNode, edges map[int][]int, dependencies map[int]int, remaining map[int]bool) [][]*issue.Issue {
	var layers [][]*issue.Issue
	for len(remaining) > 0 {
		layer := readyGraphLayer(nodes, dependencies, remaining)
		if len(layer) == 0 {
			// Nothing left has no open predecessor: the remainder is one or
			// more cycles, and peeling cannot make progress.
			break
		}

		sort.SliceStable(layer, func(i, j int) bool {
			ri := issue.PriorityRank(layer[i].Priority)
			rj := issue.PriorityRank(layer[j].Priority)
			if ri != rj {
				return ri > rj
			}
			return layer[i].ID < layer[j].ID
		})

		layers = append(layers, layer)
		for _, iss := range layer {
			delete(remaining, iss.ID)
			for _, dependent := range edges[iss.ID] {
				if remaining[dependent] {
					dependencies[dependent]--
				}
			}
		}
	}

	return layers
}

func readyGraphLayer(nodes []graphNode, dependencies map[int]int, remaining map[int]bool) []*issue.Issue {
	var layer []*issue.Issue
	for _, node := range nodes {
		id := node.issue.ID
		if remaining[id] && dependencies[id] == 0 {
			layer = append(layer, node.issue)
		}
	}
	return layer
}

func printGraphGroup(w io.Writer, heading string, group []*issue.Issue) {
	_, _ = fmt.Fprintln(w, heading)
	for _, iss := range group {
		_, _ = fmt.Fprintf(w, "  #%d  %s [%s, %s]\n", iss.ID, iss.Title, iss.Status, iss.Priority)
	}
	_, _ = fmt.Fprintln(w)
}

func printGraphCycle(w io.Writer, remaining map[int]bool) {
	if len(remaining) == 0 {
		return
	}
	ids := make([]int, 0, len(remaining))
	for id := range remaining {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("#%d", id)
	}
	_, _ = fmt.Fprintf(w, "Cycle: %s\n", strings.Join(parts, " "))
}

// printDOT renders Graphviz DOT for the visible subgraph. Every node carries
// the ID, title, status and priority, and every dependency edge is emitted once,
// so a diamond does not print the shared target twice. Titles are quoted with
// backslash and quote escaping, because a raw quote would end the label early
// and produce a file dot rejects.
//
// DOT only shows structure, not scheduling: the header says how to render it.
func printDOT(w io.Writer, issues []*issue.Issue, issueMap map[int]*issue.Issue, rootID int) {
	edges := visibleGraphEdges(issues, issueMap)
	nodes := graphSubgraph(issues, issueMap, rootID, edges)
	if len(nodes) == 0 {
		return
	}

	_, _ = fmt.Fprintln(w, "// issues graph --dot | dot -Tsvg > graph.svg")
	_, _ = fmt.Fprintln(w, "// Structure only: this shows dependency edges, not scheduling layers.")
	_, _ = fmt.Fprintln(w, "digraph issues {")
	_, _ = fmt.Fprintln(w, "    rankdir=LR;")

	for _, node := range nodes {
		label := fmt.Sprintf("#%d %s [%s, %s]", node.issue.ID, node.issue.Title, node.issue.Status, node.issue.Priority)
		_, _ = fmt.Fprintf(w, "    n%d [label=%s];\n", node.issue.ID, dotQuote(label))
	}

	for _, node := range nodes {
		for _, bid := range edges[node.issue.ID] {
			_, _ = fmt.Fprintf(w, "    n%d -> n%d;\n", node.issue.ID, bid)
		}
	}

	_, _ = fmt.Fprintln(w, "}")
}

// dotQuote wraps a label in double quotes and escapes backslash and quote,
// which are the two characters that would otherwise end or corrupt it.
func dotQuote(label string) string {
	escaped := strings.ReplaceAll(label, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, "\"", "\\\"")
	return "\"" + escaped + "\""
}
