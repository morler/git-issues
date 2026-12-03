package issue

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DateLayout is the one date format in the schema. Every dated field has day
// precision: defer-until, created, updated and closed all parse with it, so a
// sub-day ordering the schema does not have cannot sneak in through a
// timestamp.
const DateLayout = "2006-01-02"

// DeferredOn reports whether iss is hidden from next on now.
//
// deferred is deliberately not blocked: blocked means an open dependency
// exists, deferred means a human asked for silence. The two must stay
// separable, so this check never looks at relations.
//
// A bare deferred with no defer-until is a permanent icebox until undefer. A
// dated defer wakes up on its own: the comparison is read-only and done on
// every call, so no background task rewrites the file. Dates are day
// precision, so the wake-up is at local midnight: a defer-until equal to
// today is already due.
func DeferredOn(iss *Issue, now time.Time) bool {
	if iss.DeferUntil == "" {
		return iss.Deferred
	}

	due, err := time.ParseInLocation(DateLayout, iss.DeferUntil, now.Location())
	if err != nil {
		// A malformed date is a data defect for check to report; treating it as
		// deferred would hide the issue forever, so it stays visible.
		return iss.Deferred
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return today.Before(due)
}

// ParseDeferUntil resolves the --until value to a stored date. Accepted forms
// are YYYY-MM-DD, +Nd, +Nw, and tomorrow. Relative forms use now, so tests pin
// it; the result is normalised to DateLayout and no time of day is kept.
func ParseDeferUntil(value string, now time.Time) (string, error) {
	switch {
	case value == "tomorrow":
		return now.AddDate(0, 0, 1).Format(DateLayout), nil
	case strings.HasPrefix(value, "+") && strings.HasSuffix(value, "d"):
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(value, "+"), "d"))
		if err != nil || n <= 0 {
			return "", fmt.Errorf("invalid --until %q, must be YYYY-MM-DD, +Nd, +Nw or tomorrow", value)
		}
		return now.AddDate(0, 0, n).Format(DateLayout), nil
	case strings.HasPrefix(value, "+") && strings.HasSuffix(value, "w"):
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(value, "+"), "w"))
		if err != nil || n <= 0 {
			return "", fmt.Errorf("invalid --until %q, must be YYYY-MM-DD, +Nd, +Nw or tomorrow", value)
		}
		return now.AddDate(0, 0, n*7).Format(DateLayout), nil
	}

	if _, err := time.Parse(DateLayout, value); err != nil {
		return "", fmt.Errorf("invalid --until %q, must be YYYY-MM-DD, +Nd, +Nw or tomorrow", value)
	}
	return value, nil
}
