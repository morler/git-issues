package issue

// IsReady reports whether an open or in-progress issue has no open or
// in-progress dependency. next, stats and the post-close suggestion all use
// this one rule, so they cannot drift. The status precondition stays with the
// callers because next also filters by priority and label.
func IsReady(iss *Issue, issueMap map[int]*Issue) bool {
	for _, depID := range iss.Relations.DependsOn {
		dep, ok := issueMap[depID]
		if ok && (dep.Status == StatusOpen || dep.Status == StatusInProgress) {
			return false
		}
	}
	return true
}

// BlockedBy returns the IDs of the open or in-progress issues that iss
// depends on. IDs without a file are not blockers: that is a dangling
// reference for check to report, not a reason to hide work.
func BlockedBy(iss *Issue, issueMap map[int]*Issue) []int {
	var blocked []int
	for _, depID := range iss.Relations.DependsOn {
		dep, ok := issueMap[depID]
		if ok && (dep.Status == StatusOpen || dep.Status == StatusInProgress) {
			blocked = append(blocked, depID)
		}
	}
	return blocked
}

// ReadyIssues returns every open or in-progress issue with no open or
// in-progress dependency, in input order. It is the shared definition of
// actionable that next and stats render around.
func ReadyIssues(issues []*Issue) []*Issue {
	issueMap := make(map[int]*Issue, len(issues))
	for _, iss := range issues {
		issueMap[iss.ID] = iss
	}

	ready := make([]*Issue, 0, len(issues))
	for _, iss := range issues {
		if iss.Status != StatusOpen && iss.Status != StatusInProgress {
			continue
		}
		if IsReady(iss, issueMap) {
			ready = append(ready, iss)
		}
	}
	return ready
}

// UnblockedBy returns the open or in-progress issues that depend on closedID
// and are ready now that it is closed. Because the only changed edge is the
// dependency on closedID, an issue still lists it in DependsOn and is ready
// only when its other dependencies are resolved too, which is exactly the
// set that this close unlocked.
func UnblockedBy(issues []*Issue, closedID int) []*Issue {
	issueMap := make(map[int]*Issue, len(issues))
	for _, iss := range issues {
		issueMap[iss.ID] = iss
	}

	var unblocked []*Issue
	for _, iss := range issues {
		if iss.Status != StatusOpen && iss.Status != StatusInProgress {
			continue
		}
		if !containsInt(iss.Relations.DependsOn, closedID) {
			continue
		}
		if IsReady(iss, issueMap) {
			unblocked = append(unblocked, iss)
		}
	}
	return unblocked
}

func containsInt(slice []int, val int) bool {
	for _, v := range slice {
		if v == val {
			return true
		}
	}
	return false
}
