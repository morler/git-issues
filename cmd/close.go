package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/steviee/git-issues/internal/config"
	"github.com/steviee/git-issues/internal/git"
	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func init() {
	closeCmd.Flags().Bool("wontfix", false, "Close as wontfix")
	closeCmd.Flags().String("reason", "", "Reason for closing")
	closeCmd.Flags().Bool("force", false, "Close even if there are open blockers (skips the prompt)")
	closeCmd.Flags().Bool("suggest-next", false, "After closing, list issues that this close unblocked")
	closeCmd.Flags().Bool("claim-next", false, "After closing, claim the first issue this close unblocked (implies --suggest-next)")
	rootCmd.AddCommand(closeCmd)
}

var closeCmd = &cobra.Command{
	Use:   "close <id>",
	Short: "Close an issue",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0])
		if err != nil {
			return err
		}

		issuesDir, err := issue.IssuesDir()
		if err != nil {
			return err
		}

		cfg, err := config.Load(issuesDir)
		if err != nil {
			return err
		}

		iss, err := issue.LoadByID(issuesDir, id)
		if err != nil {
			return err
		}

		// Check for open blockers
		force, _ := cmd.Flags().GetBool("force")
		proceed, err := closeWithBlockersGate(issuesDir, iss, force)
		if err != nil {
			return err
		}
		if !proceed {
			return nil
		}

		wontfix, _ := cmd.Flags().GetBool("wontfix")
		reason, _ := cmd.Flags().GetString("reason")

		if wontfix {
			iss.Status = "wontfix"
		} else {
			iss.Status = "closed"
		}
		iss.Closed = issue.Today()

		if reason != "" {
			if iss.Body != "" && !strings.HasSuffix(iss.Body, "\n") {
				iss.Body += "\n"
			}
			iss.Body += "\n## Closed\n" + reason + "\n"
		}

		if err := issue.Save(issuesDir, iss); err != nil {
			return err
		}

		if cfg.AutoStage {
			_ = git.Stage(issuesDir, iss.FilePath)
		}

		fmt.Printf("Closed: #%d\n", id)

		suggestNext, _ := cmd.Flags().GetBool("suggest-next")
		claimNext, _ := cmd.Flags().GetBool("claim-next")
		return reportUnblocked(issuesDir, id, suggestNext, claimNext, cfg.AutoStage)
	},
}

func stdinIsTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// closeWithBlockersGate applies the shared close policy for one issue: open
// blockers are reported on stderr, --force skips the check, an interactive
// terminal prompts for confirmation, and non-interactive callers get a hard
// error. proceed is false when the close must not happen; err is nil when the
// user declined the prompt.
func closeWithBlockersGate(issuesDir string, iss *issue.Issue, force bool) (proceed bool, err error) {
	if force || len(iss.Relations.DependsOn) == 0 {
		return true, nil
	}

	blockers, err := openBlockers(issuesDir, iss)
	if err != nil {
		return false, err
	}
	if len(blockers) == 0 {
		return true, nil
	}

	for _, b := range blockers {
		fmt.Fprintf(os.Stderr, "Warning: #%d has open blocker: %s\n", iss.ID, b)
	}

	if !stdinIsTerminal() {
		return false, fmt.Errorf("refusing to close #%d with open blockers in non-interactive mode (use --force)", iss.ID)
	}

	fmt.Fprint(os.Stderr, "Close anyway? [y/N] ")
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(strings.ToLower(answer))
	if answer != "y" && answer != "yes" {
		fmt.Println("Aborted.")
		return false, nil
	}
	return true, nil
}

// openBlockers lists the open dependencies of iss. Dangling references are
// skipped, a read failure is returned so it cannot silently disable the guard.
func openBlockers(issuesDir string, iss *issue.Issue) ([]string, error) {
	var blockers []string
	for _, depID := range iss.Relations.DependsOn {
		dep, err := issue.LoadByID(issuesDir, depID)
		if err != nil {
			if errors.Is(err, issue.ErrNotFound) {
				continue
			}
			return nil, err
		}
		if dep.Status == "open" || dep.Status == "in-progress" {
			blockers = append(blockers, fmt.Sprintf("#%d (%s)", dep.ID, dep.Title))
		}
	}
	return blockers, nil
}

// openBlockersFrom lists the open dependencies of iss from the already loaded
// issues. IDs in alsoClosing are skipped because the same batch closes them.
func openBlockersFrom(byID map[int]*issue.Issue, iss *issue.Issue, alsoClosing map[int]bool) []string {
	var blockers []string
	for _, depID := range iss.Relations.DependsOn {
		if alsoClosing[depID] {
			continue
		}
		dep, ok := byID[depID]
		if !ok {
			continue
		}
		if dep.Status == "open" || dep.Status == "in-progress" {
			blockers = append(blockers, fmt.Sprintf("#%d (%s)", dep.ID, dep.Title))
		}
	}
	return blockers
}
