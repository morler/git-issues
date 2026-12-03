package issue

import (
	"reflect"
	"testing"
)

// readyFixture builds a small graph: 1 blocks 2, 1 blocks 3, 2 blocks 4 and
// 3 blocks 4, so 4 is a diamond join and 5 is isolated.
func readyFixture() []*Issue {
	return []*Issue{
		{ID: 1, Title: "One", Status: StatusOpen},
		{ID: 2, Title: "Two", Status: StatusOpen, Relations: Relations{DependsOn: []int{1}}},
		{ID: 3, Title: "Three", Status: StatusInProgress, Relations: Relations{DependsOn: []int{1}}},
		{ID: 4, Title: "Four", Status: StatusOpen, Relations: Relations{DependsOn: []int{2, 3}}},
		{ID: 5, Title: "Five", Status: StatusOpen},
	}
}

func TestReadyIssues(t *testing.T) {
	ready := ReadyIssues(readyFixture())

	var ids []int
	for _, iss := range ready {
		ids = append(ids, iss.ID)
	}
	if want := []int{1, 5}; !reflect.DeepEqual(ids, want) {
		t.Errorf("ready = %v, want %v (input order, blocked work excluded)", ids, want)
	}
}

func TestReadyIssuesExcludesClosedStatuses(t *testing.T) {
	issues := []*Issue{
		{ID: 1, Status: StatusOpen},
		{ID: 2, Status: StatusInProgress},
		{ID: 3, Status: StatusClosed},
		{ID: 4, Status: StatusWontfix},
	}

	var ids []int
	for _, iss := range ReadyIssues(issues) {
		ids = append(ids, iss.ID)
	}
	if want := []int{1, 2}; !reflect.DeepEqual(ids, want) {
		t.Errorf("ready = %v, want %v", ids, want)
	}
}

func TestIsReadyDanglingReferenceIsNotBlocking(t *testing.T) {
	issues := []*Issue{
		{ID: 1, Status: StatusOpen, Relations: Relations{DependsOn: []int{99}}},
	}
	issueMap := map[int]*Issue{1: issues[0]}

	if !IsReady(issues[0], issueMap) {
		t.Error("IsReady = false, want true: a dangling reference is not a blocker")
	}
}

func TestBlockedBy(t *testing.T) {
	issues := readyFixture()
	issueMap := map[int]*Issue{}
	for _, iss := range issues {
		issueMap[iss.ID] = iss
	}

	if got := BlockedBy(issues[3], issueMap); !reflect.DeepEqual(got, []int{2, 3}) {
		t.Errorf("BlockedBy(#4) = %v, want [2 3]", got)
	}
	if got := BlockedBy(issues[0], issueMap); got != nil {
		t.Errorf("BlockedBy(#1) = %v, want nil", got)
	}
}

func TestUnblockedBy(t *testing.T) {
	issues := readyFixture()
	// The caller closes the issue before asking what it unlocked.
	issues[0].Status = StatusClosed

	// #2 and #3 both depend only on #1, so closing #1 unblocks both. #4 stays
	// blocked: it also depends on #2 and #3.
	var ids []int
	for _, iss := range UnblockedBy(issues, 1) {
		ids = append(ids, iss.ID)
	}
	if want := []int{2, 3}; !reflect.DeepEqual(ids, want) {
		t.Errorf("UnblockedBy(#1) = %v, want %v", ids, want)
	}

	if got := UnblockedBy(issues, 99); got != nil {
		t.Errorf("UnblockedBy(#99) = %v, want nil", got)
	}
}

func TestUnblockedBySkipsClosedDependents(t *testing.T) {
	issues := []*Issue{
		{ID: 1, Status: StatusClosed},
		{ID: 2, Status: StatusClosed, Relations: Relations{DependsOn: []int{1}}},
		{ID: 3, Status: StatusWontfix, Relations: Relations{DependsOn: []int{1}}},
	}

	if got := UnblockedBy(issues, 1); got != nil {
		t.Errorf("UnblockedBy(#1) = %v, want nil: closed dependents are not work", got)
	}
}

func TestUnblockedByPartialDependenciesStaysBlocked(t *testing.T) {
	issues := []*Issue{
		{ID: 1, Status: StatusClosed},
		{ID: 2, Status: StatusOpen},
		{ID: 3, Status: StatusOpen, Relations: Relations{DependsOn: []int{1, 2}}},
	}

	if got := UnblockedBy(issues, 1); got != nil {
		t.Errorf("UnblockedBy(#1) = %v, want nil: #3 still depends on open #2", got)
	}
}
