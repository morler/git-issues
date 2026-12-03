package issue

import (
	"reflect"
	"testing"
)

// graphIssue builds an issue with the given ordering relations, so a test case
// reads like the graph it describes.
func graphIssue(id int, blocks, dependsOn []int) *Issue {
	return &Issue{
		ID:     id,
		Title:  "issue",
		Status: StatusOpen,
		Relations: Relations{
			Blocks:    blocks,
			DependsOn: dependsOn,
		},
	}
}

func TestFindCycleNoCycle(t *testing.T) {
	tests := []struct {
		name   string
		issues []*Issue
	}{
		{
			name:   "empty",
			issues: nil,
		},
		{
			name:   "single issue without relations",
			issues: []*Issue{graphIssue(1, nil, nil)},
		},
		{
			name:   "chain",
			issues: []*Issue{graphIssue(1, []int{2}, nil), graphIssue(2, []int{3}, nil), graphIssue(3, nil, nil)},
		},
		{
			name: "diamond",
			issues: []*Issue{
				graphIssue(1, []int{2, 3}, nil),
				graphIssue(2, []int{4}, nil),
				graphIssue(3, []int{4}, nil),
				graphIssue(4, nil, nil),
			},
		},
		{
			name: "dangling reference is not a cycle",
			issues: []*Issue{
				graphIssue(1, []int{99}, nil),
			},
		},
		{
			name: "related-to is not ordering",
			issues: []*Issue{
				{ID: 1, Relations: Relations{RelatedTo: []int{2}}},
				{ID: 2, Relations: Relations{RelatedTo: []int{1}}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if cycle := FindCycle(tt.issues, 0, 0); cycle != nil {
				t.Fatalf("FindCycle = %v, want nil", cycle)
			}
			if cycles := FindAllCycles(tt.issues); len(cycles) != 0 {
				t.Fatalf("FindAllCycles = %v, want none", cycles)
			}
		})
	}
}

func TestFindCycleBloch(t *testing.T) {
	tests := []struct {
		name   string
		issues []*Issue
		want   []int
	}{
		{
			name:   "direct two-node loop via blocks",
			issues: []*Issue{graphIssue(1, []int{2}, nil), graphIssue(2, []int{1}, nil)},
			want:   []int{1, 2, 1},
		},
		{
			name: "three-node loop",
			issues: []*Issue{
				graphIssue(1, []int{2}, nil),
				graphIssue(2, []int{3}, nil),
				graphIssue(3, []int{1}, nil),
			},
			want: []int{1, 2, 3, 1},
		},
		{
			name: "loop mixing blocks and depends-on",
			issues: []*Issue{
				graphIssue(1, []int{2}, []int{3}), // 1 blocks 2 and depends-on 3
				graphIssue(2, nil, []int{1}),      // 2 depends-on 1
				graphIssue(3, []int{1}, []int{2}), // 3 blocks 1 and depends-on 2
			},
			want: []int{1, 2, 3, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FindCycle(tt.issues, 0, 0)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("FindCycle = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWouldCreateCycle(t *testing.T) {
	// 1 -> 2 via blocks. Adding 2 blocks 1 must be refused; adding 1 depends-on
	// 2 is the same edge and must be refusable too.
	issues := []*Issue{graphIssue(1, []int{2}, nil), graphIssue(2, nil, nil)}

	tests := []struct {
		name     string
		source   int
		relation string
		target   int
		want     []int
	}{
		{"blocks closes the loop", 2, RelationBlocks, 1, []int{1, 2, 1}},
		{"depends-on closes the loop", 1, RelationDependsOn, 2, []int{1, 2, 1}},
		{"blocks extends the chain", 2, RelationBlocks, 3, nil},
		{"depends-on in the same direction", 2, RelationDependsOn, 1, nil},
		{"related-to is exempt", 2, RelationRelatedTo, 1, nil},
		{"duplicates is exempt", 2, RelationDuplicates, 1, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WouldCreateCycle(issues, tt.source, tt.relation, tt.target)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("WouldCreateCycle = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFindAllCyclesDeduplicates(t *testing.T) {
	// Two separate loops: 1<->2 and 3<->4.
	issues := []*Issue{
		graphIssue(1, []int{2}, nil),
		graphIssue(2, []int{1}, nil),
		graphIssue(3, []int{4}, nil),
		graphIssue(4, []int{3}, nil),
	}

	cycles := FindAllCycles(issues)
	if len(cycles) != 2 {
		t.Fatalf("FindAllCycles = %v, want 2 cycles", cycles)
	}
	if cycles[0][0] != 1 || cycles[1][0] != 3 {
		t.Fatalf("cycles = %v, want them ordered by smallest ID", cycles)
	}
}

func TestFindAllCyclesReportsOnePerComponent(t *testing.T) {
	// 1<->2<->3 is one strongly connected component with several cycles; a
	// human fixes it once, so it is reported once.
	issues := []*Issue{
		graphIssue(1, []int{2}, nil),
		graphIssue(2, []int{3}, nil),
		graphIssue(3, []int{1, 2}, nil),
	}

	cycles := FindAllCycles(issues)
	if len(cycles) != 1 {
		t.Fatalf("FindAllCycles = %v, want 1 cycle", cycles)
	}
	if !reflect.DeepEqual(cycles[0], []int{1, 2, 3, 1}) {
		t.Fatalf("cycle = %v, want [1 2 3 1]", cycles[0])
	}
}

func TestFormatCycle(t *testing.T) {
	if got, want := FormatCycle([]int{1, 2, 1}), "#1 -> #2 -> #1"; got != want {
		t.Fatalf("FormatCycle = %q, want %q", got, want)
	}
}
