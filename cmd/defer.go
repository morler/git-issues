package cmd

import (
	"fmt"
	"time"

	"github.com/steviee/git-issues/internal/config"
	"github.com/steviee/git-issues/internal/git"
	"github.com/steviee/git-issues/internal/issue"

	"github.com/spf13/cobra"
)

func init() {
	deferCmd.Flags().String("until", "", "Wake up on this date (YYYY-MM-DD, +Nd, +Nw, tomorrow)")
	deferCmd.Flags().String("reason", "", "Reason for deferring, appended as a dated note")
	undeferCmd.Flags().String("reason", "", "Reason for undeferring, appended as a dated note")
	rootCmd.AddCommand(deferCmd)
	rootCmd.AddCommand(undeferCmd)
}

// deferNow is the clock for resolving relative --until values. Tests replace
// it so +1d asserts a fixed date instead of depending on when the suite runs.
// It must stay a variable: a const or an inlined time.Now() call would make
// those tests flaky.
var deferNow = time.Now

var deferCmd = &cobra.Command{
	Use:   "defer <id>",
	Short: "Snooze an issue until a date, or permanently",
	Long: "Hide an issue from next without calling it abandoned. deferred is not blocked: " +
		"blocked means an open dependency exists, deferred means a human asked for silence, " +
		"and the two stay separable. Without --until the issue is deferred until undefer. " +
		"With --until it wakes up on its own: now >= defer-until counts as due, the check " +
		"runs on every read and never rewrites the file, so there is no background task. " +
		"Dates use day precision (YYYY-MM-DD), so the wake-up is at local midnight and a " +
		"defer-until equal to today is already due. --reason appends a dated note through " +
		"the same helper issues note uses. list and next hide deferred issues by default; " +
		"list --include-deferred shows them. This is not a status: the issue stays open and " +
		"state is derived at read time, not stored as open|deferred.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0])
		if err != nil {
			return err
		}

		until, _ := cmd.Flags().GetString("until")
		reason, _ := cmd.Flags().GetString("reason")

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

		// A resolved date is stored as-is with no time of day: keeping a
		// timestamp here would imply an ordering the rest of the schema lacks.
		resolved := ""
		if until != "" {
			resolved, err = issue.ParseDeferUntil(until, deferNow())
			if err != nil {
				return err
			}
		}

		// Exactly one mechanism is active: a dated defer clears the permanent
		// flag, so DeferredOn cannot have to disambiguate two sources of truth.
		if resolved == "" {
			iss.Deferred = true
			iss.DeferUntil = ""
		} else {
			iss.Deferred = false
			iss.DeferUntil = resolved
		}

		if reason != "" {
			iss.Body = appendNote(iss.Body, issue.Today(), reason)
		}

		if err := issue.Save(issuesDir, iss); err != nil {
			return err
		}

		if cfg.AutoStage {
			_ = git.Stage(issuesDir, iss.FilePath)
		}

		if resolved == "" {
			fmt.Printf("Deferred: #%d %s (until undefer)\n", id, iss.Title)
		} else {
			fmt.Printf("Deferred: #%d %s (until %s)\n", id, iss.Title, resolved)
		}
		return nil
	},
}

var undeferCmd = &cobra.Command{
	Use:   "undefer <id>",
	Short: "Wake a deferred issue up now",
	Long: "Clear both the permanent deferred flag and any defer-until date, so the issue " +
		"returns to next immediately. It does not change status, relations or the body unless " +
		"--reason is given. Read-only aside from that one write; no files are staged unless " +
		"auto_stage is on.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0])
		if err != nil {
			return err
		}

		reason, _ := cmd.Flags().GetString("reason")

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

		iss.Deferred = false
		iss.DeferUntil = ""

		if reason != "" {
			iss.Body = appendNote(iss.Body, issue.Today(), reason)
		}

		if err := issue.Save(issuesDir, iss); err != nil {
			return err
		}

		if cfg.AutoStage {
			_ = git.Stage(issuesDir, iss.FilePath)
		}

		fmt.Printf("Undeferred: #%d %s\n", id, iss.Title)
		return nil
	},
}
