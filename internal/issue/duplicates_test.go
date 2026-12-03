package issue

import (
	"reflect"
	"testing"
)

func TestDuplicateTokens(t *testing.T) {
	tests := []struct {
		name  string
		title string
		want  []string
	}{
		{"lowercases and splits", "Fix Login Bug", []string{"bug", "fix", "login"}},
		{"drops short words", "Add a UI to the app", []string{"add", "app"}},
		{"drops stop words", "the bug and the fix", []string{"bug", "fix"}},
		{"keeps digits", "Retry HTTP 422", []string{"422", "http", "retry"}},
		{"punctuation splits", "auth: keys, tokens!", []string{"auth", "keys", "tokens"}},
		{"cjk run stays whole", "修复 登录 缺陷", []string{"修复", "登录", "缺陷"}},
		{"cjk without spaces", "修复登录缺陷", []string{"修复登录缺陷"}},
		{"empty", "", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// DuplicateTokens returns a set, so compare membership, not order.
			got := DuplicateTokens(tt.title)
			if len(got) != len(tt.want) {
				t.Fatalf("DuplicateTokens(%q) = %v, want %v", tt.title, got, tt.want)
			}
			for _, want := range tt.want {
				if !got[want] {
					t.Errorf("DuplicateTokens(%q) = %v, want it to contain %q", tt.title, got, want)
				}
			}
		})
	}
}

func TestJaccard(t *testing.T) {
	tests := []struct {
		name string
		a, b []string
		want float64
	}{
		{"identical", []string{"login", "bug"}, []string{"login", "bug"}, 1},
		{"disjoint", []string{"login", "bug"}, []string{"dark", "mode"}, 0},
		{"one shared of three", []string{"login", "bug", "auth"}, []string{"login", "dark", "mode"}, 0.2},
		{"subset", []string{"login", "bug"}, []string{"login", "bug", "auth"}, 2.0 / 3.0},
		{"empty left", nil, []string{"login"}, 0},
		{"empty both", nil, nil, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := toSet(tt.a)
			b := toSet(tt.b)
			if got := Jaccard(a, b); got != tt.want {
				t.Errorf("Jaccard(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func toSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, v := range values {
		set[v] = true
	}
	return set
}

func TestFindDuplicatePairs(t *testing.T) {
	issues := []*Issue{
		{ID: 1, Title: "Fix login bug"},
		{ID: 2, Title: "Fix the login bug"}, // same words, stop word differs
		{ID: 3, Title: "Add dark mode"},     // unrelated
		{ID: 4, Title: "Bug in login flow"}, // shares two of four
		{ID: 5, Title: "Login"},             // short word is kept
		{ID: 6, Title: "Fix login bug", Status: StatusClosed},
	}

	pairs := FindDuplicatePairs(issues, 0.6)

	// #1, #2 and #6 normalise to the same tokens {bug, fix, login}, so all
	// three pairs score 1.0 and order by ID. #4 shares {bug, login} with each,
	// scoring 0.5 = 2/(3+4-2), below 0.6. #3 and #5 share nothing.
	var ids [][2]int
	for _, p := range pairs {
		ids = append(ids, [2]int{p.A, p.B})
	}
	want := [][2]int{{1, 2}, {1, 6}, {2, 6}}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("pairs = %v, want %v", ids, want)
	}
	for _, p := range pairs {
		if p.A > p.B {
			t.Errorf("pair %+v is not ordered a < b", p)
		}
	}
}

func TestFindDuplicatePairsThresholdOne(t *testing.T) {
	issues := []*Issue{
		{ID: 1, Title: "Fix login bug"},
		{ID: 2, Title: "Fix the login bug"},
		{ID: 3, Title: "Login bug"},
	}

	pairs := FindDuplicatePairs(issues, 1.0)
	// At 1.0 #3 "Login bug" still shares two of three tokens with #1/#2 and is
	// correctly excluded: "Fix" is part of the set, not a stop word.
	if len(pairs) != 1 || pairs[0].A != 1 || pairs[0].B != 2 || pairs[0].Score != 1 {
		t.Errorf("pairs = %+v, want only #1 ~ #2 at 1.0", pairs)
	}
}

func TestFindDuplicatePairsNoOverlapIsSilent(t *testing.T) {
	issues := []*Issue{
		{ID: 1, Title: "Add dark mode"},
		{ID: 2, Title: "Fix login bug"},
	}

	if pairs := FindDuplicatePairs(issues, 0); len(pairs) != 0 {
		t.Errorf("pairs = %v, want none: no shared tokens means no pair", pairs)
	}
}
