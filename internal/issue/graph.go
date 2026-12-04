package issue

import (
	"fmt"
	"sort"
	"strings"
)

// PrecedenceEdges maps every issue to the issues that must come after it.
// Only blocks and depends-on carry ordering; related-to and duplicates are
// informational and never constrain sequencing.
//
// "A blocks B" means A has to happen first, so the edge is A -> B.
// "A depends-on B" means B has to happen first, so the edge is B -> A.
// Both spellings therefore feed the same precedence graph, which is what a
// cycle check needs: a diamond DAG stays acyclic and a real loop shows up once.
func PrecedenceEdges(issues []*Issue) map[int][]int {
	edges := make(map[int][]int, len(issues))
	for _, iss := range issues {
		if _, ok := edges[iss.ID]; !ok {
			edges[iss.ID] = nil
		}
		edges[iss.ID] = append(edges[iss.ID], iss.Relations.Blocks...)
	}
	for _, iss := range issues {
		for _, prerequisite := range iss.Relations.DependsOn {
			edges[prerequisite] = append(edges[prerequisite], iss.ID)
		}
	}
	return edges
}

// knownIDs returns the ID set of issues, sorted, for deterministic traversal.
func knownIDs(issues []*Issue) []int {
	known := make(map[int]bool, len(issues))
	for _, iss := range issues {
		known[iss.ID] = true
	}
	ids := make([]int, 0, len(known))
	for id := range known {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

// prune drops edges that point at IDs without an issue file. A dangling
// reference is an orphan, reported by check, and must not look like a loop.
func prune(edges map[int][]int, known map[int]bool) {
	for id := range edges {
		if !known[id] {
			delete(edges, id)
			continue
		}
		kept := edges[id][:0]
		for _, target := range edges[id] {
			if known[target] {
				kept = append(kept, target)
			}
		}
		edges[id] = kept
	}
}

// FindCycle returns one precedence cycle as a node sequence where the first
// and last element are the same issue, for example [1 2 1]. It returns nil
// when the graph is acyclic.
//
// extraSource and extraTarget add one hypothetical edge before the search,
// which lets AddRelation reject an edge that would close a loop without
// writing anything to disk. Pass 0, 0 to inspect the stored graph.
func FindCycle(issues []*Issue, extraSource, extraTarget int) []int {
	ids := knownIDs(issues)
	known := make(map[int]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}

	edges := PrecedenceEdges(issues)
	if extraSource != 0 && extraTarget != 0 {
		known[extraSource] = true
		known[extraTarget] = true
		edges[extraSource] = append(edges[extraSource], extraTarget)
	}
	prune(edges, known)

	return findCycle(edges, ids, known)
}

// findCycle is an iterative three-colour DFS. A node on the current DFS stack
// (grey) that is reached again closes a cycle; a node finished earlier (black)
// cannot, which is what keeps a diamond DAG from looking like a loop.
func findCycle(edges map[int][]int, ids []int, known map[int]bool) []int {
	const (
		white = 0
		grey  = 1
		black = 2
	)

	colour := make(map[int]int, len(known))
	parent := make(map[int]int, len(known))

	type frame struct {
		id   int
		next int
	}

	for _, start := range ids {
		if !known[start] || colour[start] != white {
			continue
		}

		colour[start] = grey
		stack := []frame{{id: start}}

		for len(stack) > 0 {
			top := &stack[len(stack)-1]

			if top.next >= len(edges[top.id]) {
				colour[top.id] = black
				stack = stack[:len(stack)-1]
				continue
			}

			target := edges[top.id][top.next]
			top.next++

			switch colour[target] {
			case white:
				colour[target] = grey
				parent[target] = top.id
				stack = append(stack, frame{id: target})
			case grey:
				return buildCycle(parent, top.id, target)
			}
		}
	}

	return nil
}

// buildCycle walks parent links from the node that found the back edge up to
// the target of that edge, then closes the loop. The parent chain is unique,
// so the result is the actual cycle and never a shortcut across the graph.
func buildCycle(parent map[int]int, from, to int) []int {
	path := []int{from}
	for current := from; current != to; {
		previous, ok := parent[current]
		if !ok {
			// Defensive: a grey node always has a parent unless it is the
			// root of the DFS, in which case the loop would have closed there.
			return append(path, to)
		}
		current = previous
		path = append(path, current)
	}

	// path is [from ... to]; reverse it so the sequence reads along the edges.
	for left, right := 0, len(path)-1; left < right; left, right = left+1, right-1 {
		path[left], path[right] = path[right], path[left]
	}
	return append(path, path[0])
}

// FormatCycle renders a cycle path, for example "#1 -> #2 -> #1".
func FormatCycle(cycle []int) string {
	parts := make([]string, len(cycle))
	for i, id := range cycle {
		parts[i] = fmt.Sprintf("#%d", id)
	}
	return strings.Join(parts, " -> ")
}

// WouldCreateCycle reports the cycle that adding source relation target would
// close, or nil when the edge is safe. It is only meaningful for blocks and
// depends-on; callers must not use it for related-to or duplicates.
func WouldCreateCycle(issues []*Issue, sourceID int, relation string, targetID int) []int {
	from, to := sourceID, targetID
	switch relation {
	case RelationBlocks:
		// "A blocks B" is already the precedence edge A -> B.
	case RelationDependsOn:
		// "A depends-on B" is the same precedence edge as "B blocks A".
		from, to = targetID, sourceID
	default:
		// related-to and duplicates carry no ordering, so no edge is added.
		return nil
	}
	return FindCycle(issues, from, to)
}

// FindAllCycles reports one cycle per strongly connected component that
// contains a loop, ordered by the smallest issue ID in the component. Two
// different loops in the same component are the same defect for a human to
// untangle, and reporting one cycle keeps the output actionable.
func FindAllCycles(issues []*Issue) [][]int {
	ids := knownIDs(issues)
	known := make(map[int]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}

	edges := PrecedenceEdges(issues)
	prune(edges, known)

	var cycles [][]int
	for _, component := range stronglyConnected(edges, ids) {
		if len(component) == 1 && !hasEdge(edges, component[0], component[0]) {
			continue
		}
		members := make(map[int]bool, len(component))
		for _, id := range component {
			members[id] = true
		}
		sort.Ints(component)
		cycle := cycleWithin(edges, members, component[0])
		if cycle != nil {
			cycles = append(cycles, cycle)
		}
	}

	sort.Slice(cycles, func(i, j int) bool { return cycleKey(cycles[i]) < cycleKey(cycles[j]) })
	return cycles
}

// cycleKey is the smallest node of a cycle, which is unique per component.
func cycleKey(cycle []int) int {
	smallest := cycle[0]
	for _, id := range cycle {
		if id < smallest {
			smallest = id
		}
	}
	return smallest
}

func hasEdge(edges map[int][]int, from, to int) bool {
	for _, target := range edges[from] {
		if target == to {
			return true
		}
	}
	return false
}

// cycleWithin finds a cycle through start using only members of the component.
func cycleWithin(edges map[int][]int, members map[int]bool, start int) []int {
	const (
		white = 0
		grey  = 1
		black = 2
	)

	colour := map[int]int{start: grey}
	parent := make(map[int]int, len(members))

	type frame struct {
		id   int
		next int
	}

	stack := []frame{{id: start}}

	for len(stack) > 0 {
		top := &stack[len(stack)-1]

		if top.next >= len(edges[top.id]) {
			colour[top.id] = black
			stack = stack[:len(stack)-1]
			continue
		}

		target := edges[top.id][top.next]
		top.next++

		if !members[target] {
			continue
		}

		switch colour[target] {
		case white:
			colour[target] = grey
			parent[target] = top.id
			stack = append(stack, frame{id: target})
		case grey:
			return buildCycle(parent, top.id, target)
		}
	}

	return nil
}

// stronglyConnected runs Tarjan's algorithm iteratively, so a long dependency
// chain cannot overflow the goroutine stack. Components are sorted by their
// smallest member to keep the caller's output stable.
func stronglyConnected(edges map[int][]int, ids []int) [][]int {
	index := 0
	indices := make(map[int]int, len(ids))
	lowlink := make(map[int]int, len(ids))
	onStack := make(map[int]bool, len(ids))
	var stack []int
	var components [][]int

	type frame struct {
		id   int
		next int
	}

	for _, root := range ids {
		if _, seen := indices[root]; seen {
			continue
		}

		work := []frame{{id: root}}
		for len(work) > 0 {
			top := &work[len(work)-1]

			if top.next == 0 {
				indices[top.id] = index
				lowlink[top.id] = index
				index++
				stack = append(stack, top.id)
				onStack[top.id] = true
			}

			if top.next < len(edges[top.id]) {
				target := edges[top.id][top.next]
				top.next++

				if _, seen := indices[target]; !seen {
					work = append(work, frame{id: target})
				} else if onStack[target] && indices[target] < lowlink[top.id] {
					lowlink[top.id] = indices[target]
				}
				continue
			}

			id := top.id
			work = work[:len(work)-1]

			if len(work) > 0 {
				caller := work[len(work)-1].id
				if lowlink[id] < lowlink[caller] {
					lowlink[caller] = lowlink[id]
				}
			}

			if lowlink[id] == indices[id] {
				var component []int
				for {
					member := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[member] = false
					component = append(component, member)
					if member == id {
						break
					}
				}
				components = append(components, component)
			}
		}
	}

	return components
}
