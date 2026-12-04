package cmd

import (
	"fmt"
	"slices"
	"time"

	"github.com/steviee/git-issues/internal/git"
	"github.com/steviee/git-issues/internal/issue"
)

// reportUnblocked prints the work that closing closedID unlocked. claimNext
// implies suggestNext: listing and claiming in one command is the useful
// combination, so refusing it would only force a second call.
//
// It loads after the close has been saved. Before the close, any issue that
// lists closedID in DependsOn was blocked by it; after, the ready ones are
// exactly the set this close unlocked. Issues that also depend on other open
// work stay blocked and are not printed, because claiming them would break the
// ready rule. Deferred issues are skipped until their deferral expires.
func reportUnblocked(issuesDir string, closedID int, suggestNext, claimNext bool, autoStage bool) error {
	if !suggestNext && !claimNext {
		return nil
	}

	issues, err := issue.LoadAll(issuesDir)
	if err != nil {
		return err
	}

	now := time.Now()
	unblocked := slices.DeleteFunc(issue.UnblockedBy(issues, closedID), func(iss *issue.Issue) bool {
		return issue.DeferredOn(iss, now)
	})
	if len(unblocked) == 0 {
		// Silence here is deliberate: an empty or misleading line would make an
		// agent act on nothing.
		return nil
	}

	if !claimNext {
		for _, iss := range unblocked {
			fmt.Printf("Unblocked: #%d %s\n", iss.ID, iss.Title)
		}
		return nil
	}

	// Only the first candidate is claimed; all are still reported so the caller
	// can see the rest of the unlocked set.
	first := unblocked[0]
	for _, iss := range unblocked[1:] {
		fmt.Printf("Unblocked: #%d %s\n", iss.ID, iss.Title)
	}
	return claimNextIssue(issuesDir, first, autoStage)
}

// claimNextIssue mirrors claim: status becomes in-progress, any closed date is
// cleared, the file is written without touching updated, and it is staged only
// when auto_stage is on.
func claimNextIssue(issuesDir string, iss *issue.Issue, autoStage bool) error {
	iss.Status = issue.StatusInProgress
	iss.Closed = ""

	if err := issue.SaveRaw(issuesDir, iss); err != nil {
		return err
	}

	if autoStage {
		_ = git.Stage(issuesDir, iss.FilePath)
	}

	fmt.Printf("Claimed: #%d %s\n", iss.ID, iss.Title)
	return nil
}
