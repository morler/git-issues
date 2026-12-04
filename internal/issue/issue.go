package issue

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Statuses accepted in the `status` field.
const (
	StatusOpen       = "open"
	StatusInProgress = "in-progress"
	StatusClosed     = "closed"
	StatusWontfix    = "wontfix"
)

// Relation names, as used by the `relate`/`unrelate` commands, the `new`
// flags and the frontmatter keys.
const (
	RelationBlocks     = "blocks"
	RelationDependsOn  = "depends-on"
	RelationRelatedTo  = "related-to"
	RelationDuplicates = "duplicates"
)

var ValidStatuses = []string{StatusOpen, StatusInProgress, StatusClosed, StatusWontfix}
var ValidPriorities = []string{"low", "medium", "high", "critical"}

type Relations struct {
	Blocks     []int `yaml:"blocks,omitempty" json:"blocks,omitempty"`
	DependsOn  []int `yaml:"depends-on,omitempty" json:"depends-on,omitempty"`
	RelatedTo  []int `yaml:"related-to,omitempty" json:"related-to,omitempty"`
	Duplicates []int `yaml:"duplicates,omitempty" json:"duplicates,omitempty"`
}

type Issue struct {
	ID         int       `yaml:"id" json:"id"`
	Title      string    `yaml:"title" json:"title"`
	Status     string    `yaml:"status" json:"status"`
	Priority   string    `yaml:"priority" json:"priority"`
	Labels     []string  `yaml:"labels" json:"labels"`
	Relations  Relations `yaml:"relations,omitempty" json:"relations,omitempty"`
	Created    string    `yaml:"created" json:"created"`
	Updated    string    `yaml:"updated" json:"updated"`
	Closed     string    `yaml:"closed,omitempty" json:"closed,omitempty"`
	Deferred   bool      `yaml:"deferred,omitempty" json:"deferred,omitempty"`
	DeferUntil string    `yaml:"defer-until,omitempty" json:"defer-until,omitempty"`

	Body     string `yaml:"-" json:"-"`
	FilePath string `yaml:"-" json:"-"`
}

func ParseFile(filePath string) (*Issue, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("reading issue file: %w", err)
	}
	issue, err := Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", filePath, err)
	}
	issue.FilePath = filePath
	return issue, nil
}

func Parse(content string) (*Issue, error) {
	frontmatter, body, err := splitFrontmatter(content)
	if err != nil {
		return nil, err
	}
	var issue Issue
	if err := yaml.Unmarshal([]byte(frontmatter), &issue); err != nil {
		return nil, fmt.Errorf("parsing frontmatter: %w", err)
	}
	if issue.Labels == nil {
		issue.Labels = []string{}
	}
	issue.Body = strings.TrimPrefix(normalizeIssueLines(body), "\n")
	return &issue, nil
}

func splitFrontmatter(content string) (frontmatter, body string, err error) {
	opening, rest, _ := strings.Cut(content, "\n")
	if strings.TrimSpace(opening) != "---" {
		return "", "", fmt.Errorf("file must start with ---")
	}
	for tail := rest; tail != ""; {
		line, next, _ := strings.Cut(tail, "\n")
		if strings.TrimSpace(line) == "---" {
			return normalizeIssueLines(rest[:len(rest)-len(tail)]), next, nil
		}
		tail = next
	}
	return "", "", fmt.Errorf("missing closing --- delimiter")
}

// Keep the previous line-scanning semantics without a per-line size limit.
func normalizeIssueLines(text string) string {
	text = strings.TrimSuffix(text, "\r")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.TrimSuffix(text, "\n")
}

func Marshal(issue *Issue) []byte {
	// Marshal frontmatter
	yamlData, _ := yaml.Marshal(issue)

	var buf strings.Builder
	buf.WriteString("---\n")
	buf.Write(yamlData)
	buf.WriteString("---\n")
	if issue.Body != "" {
		buf.WriteString("\n")
		buf.WriteString(issue.Body)
		if !strings.HasSuffix(issue.Body, "\n") {
			buf.WriteString("\n")
		}
	}
	return []byte(buf.String())
}

func Validate(issue *Issue) error {
	if issue.ID <= 0 {
		return fmt.Errorf("id must be > 0")
	}
	if strings.TrimSpace(issue.Title) == "" {
		return fmt.Errorf("title must not be empty")
	}
	if !contains(ValidStatuses, issue.Status) {
		return fmt.Errorf("invalid status %q, must be one of: %s", issue.Status, strings.Join(ValidStatuses, ", "))
	}
	if !contains(ValidPriorities, issue.Priority) {
		return fmt.Errorf("invalid priority %q, must be one of: %s", issue.Priority, strings.Join(ValidPriorities, ", "))
	}
	if issue.Created == "" {
		return fmt.Errorf("created date must not be empty")
	}
	if _, err := time.Parse("2006-01-02", issue.Created); err != nil {
		return fmt.Errorf("invalid created date %q, must be YYYY-MM-DD", issue.Created)
	}
	// defer-until has day precision, like created and updated: a timestamp
	// would imply an ordering the rest of the schema does not have.
	if issue.DeferUntil != "" {
		if _, err := time.Parse("2006-01-02", issue.DeferUntil); err != nil {
			return fmt.Errorf("invalid defer-until %q, must be YYYY-MM-DD", issue.DeferUntil)
		}
	}
	return nil
}

func PriorityRank(priority string) int {
	switch priority {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func Today() string {
	return time.Now().Format("2006-01-02")
}

func contains(slice []string, val string) bool {
	for _, s := range slice {
		if s == val {
			return true
		}
	}
	return false
}
