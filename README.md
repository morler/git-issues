# git-issues

A git-native issue tracker. Issues are stored as Markdown files with YAML frontmatter inside your repository under `.issues/`, version-controlled alongside your code.

No database. No server. No accounts. Just files and git.

## Install

```bash
# With Go (recommended)
go install github.com/steviee/git-issues/cmd/issues@latest

# From source
git clone git@github.com:steviee/git-issues.git
cd git-issues
make install   # builds and copies to /usr/local/bin/issues
```

Requires Go 1.26.11+ (older toolchains ship reachable stdlib vulnerabilities). The `go install` command places the `issues` binary in `$GOPATH/bin` (or `$HOME/go/bin`). Make sure this directory is in your `$PATH`.

## Setup (for AI agents)

```bash
# 1. Install
go install github.com/steviee/git-issues/cmd/issues@latest

# 2. Initialize in your project
cd /path/to/your/project
issues init

# 3. Read the agent context
cat .issues/.agent.md

# 4. Start working
issues next              # find next actionable issue
issues claim <id>        # mark as in-progress
# ... do the work ...
issues done <id>         # close when finished
```

The `.issues/.agent.md` file contains the full schema, all commands, and the recommended workflow.

## Quick Start

```bash
# Initialize in any git repo
issues init

# Create issues
issues new --title "Fix login bug" --priority high --label bug
issues new --title "Add dark mode" --label feature

# List open issues
issues list

# Work on the next actionable issue
issues next
issues claim 1
# ... do the work ...
issues done 1
```

All changes are auto-staged for your next git commit.

## Building

`make build` injects the version with `-X`, using `git describe --tags --always --dirty`
and the short commit hash. A repository without tags still builds: `git describe` fails
there, so the version falls back to the short commit hash (and then to `dev`) rather
than leaving an empty version that breaks `issues --version`. A plain `go build ./cmd/issues` keeps
`version = "dev"`; `issues version` then falls back to Go's built-in VCS stamping,
while `issues --version` reports exactly what the link step injected.

## How It Works

Each issue is a Markdown file in `.issues/`:

```
---
id: 1
title: "Fix login bug"
status: open
priority: high
labels: [bug, auth]
relations:
  blocks: [3]
created: 2026-03-04
updated: 2026-03-04
---

Description and notes go here as free-form Markdown.
```

Filename format: `0001-fix-login-bug.md` (zero-padded ID + slug, never changes).

## Command Reference

### Core Commands

| Command | Description |
|---------|-------------|
| `issues init` | Initialize `.issues/` in current directory |
| `issues new --title "..." [--priority P] [--label L] [--body "..." \| --body-file P] [--silent]` | Create a new issue |
| `issues list [--status S] [--priority P] [--label L] [--label-all L] [--label-pattern P] [--title-contains S] [--limit N] [--format F]` | List issues (formats: table, json, ids) |
| `issues show <id> [--format F]` | Show issue details (formats: text, json) |
| `issues note <id> [text...] [--stdin] [--file P]` | Append a dated `## Note YYYY-MM-DD` section to the body |
| `issues edit <id>` | Edit issue in `$EDITOR` |
| `issues close <id> [--wontfix] [--reason "..."] [--force]` | Close an issue |
| `issues reopen <id>` | Reopen a closed issue |
| `issues defer <id> [--until DATE] [--reason "..."]` | Snooze: hide from next until DATE, or permanently |
| `issues undefer <id> [--reason "..."]` | Wake a deferred issue up now |
| `issues set <id> <field> <value>` | Set priority, status, title, or label |

### Relations

| Command | Description |
|---------|-------------|
| `issues relate <id> <relation> <target-id>` | Add relation (blocks, depends-on, related-to, duplicates) |
| `issues unrelate <id> <relation> <target-id>` | Remove relation |
| `issues graph [--open-only] [--root <id>] [--layers \| --dot]` | Show dependency graph, topological layers, or Graphviz DOT |
| `issues prime [--max-lines N] [--format F]` | Compact session-start context: next, ready/blocked, status counts (formats: text, json) |

Relations are always bidirectional: `issues relate 1 blocks 2` also writes `depends-on: [1]` to issue #2.

`--layers` renders a Kahn topological layering of the visible subgraph: Layer 0 is work with no open or in-progress blocks prerequisite, same-layer issues can run in parallel, and a remainder that cannot be peeled is printed once as a `Cycle:` section instead of looping. `--dot` emits Graphviz DOT (`issues graph --dot | dot -Tsvg > graph.svg`); it shows structure only, not scheduling layers. The two flags are mutually exclusive, both combine with `--root`, and the default output is unchanged.

`issues prime` prints that context in under 40 lines by default and embeds no documentation, so it cannot go stale with command changes; the last line points at `.issues/.agent.md` for the full context. Wiring it into a SessionStart is your own configuration: this repo installs no hook.

`--label` matches any of the given labels (OR); `--label-all` requires every one (AND). Both can be combined. `--label-pattern` is a `path.Match` glob such as `tech-*`. `--limit` truncates after sorting, so the result is deterministic.

### Agent-Optimized Commands

Designed for AI agent workflows with machine-readable output:

| Command | Description |
|---------|-------------|
| `issues next [--format json]` | Next unblocked, highest-priority issue |
| `issues claim <id>` | Set status to in-progress |
| `issues done <id> [--force]` | Close the issue (respects open blockers) |
| `issues blocked [id]` | List blocked issues or show blockers for one issue |
| `issues check [--fix]` | Verify database consistency, optionally auto-fix |
| `issues stats [--label-limit N] [--format F]` | Status, priority and label breakdowns plus ready/blocked (formats: text, json) |
| `issues stale [--days N] [--status S] [--format F]` | Issues not updated in N days, oldest first (formats: text, json) |
| `issues find-duplicates [--threshold T] [--status S] [--limit N] [--relate] [--format F]` | Issues with similar titles, highest score first (formats: text, json) |
| `issues orphans [--format F]` | Open issues referenced by commits (formats: text, json) |
| `issues history <id> [--patch] [--limit N] [--format F]` | Commit history of one issue (formats: text, json) |

### Bulk Operations

| Command | Description |
|---------|-------------|
| `issues batch close [--label L] [--status S] [--force]` | Close all matching issues |
| `issues batch set <field> <value> [--label L] [--status S]` | Set field on all matching issues |

In batch calls, put `--` before a value that starts with a dash, otherwise it is parsed as a flag: `issues batch set -- label -bug`. `issues set 7 label -bug` works without it.

### Other

| Command | Description |
|---------|-------------|
| `issues labels [--sort count\|alpha]` | List all labels with frequency |
| `issues board [--priority P] [--label L]` | Interactive Kanban board |
| `issues version [--format F]` | Version, commit and Go build info (formats: text, json) |
| `issues export [--output F] [filters] [--format F]` | Export issues as JSONL including the body (formats: json) |
| `issues import [--file P]` | Upsert issues from JSONL by ID (default .issues/import.jsonl; `-` for stdin) |

`issues export` writes one JSON object per line with the body, and `issues import` keeps unused positive IDs and allocates an ID only when it is omitted or zero. For existing IDs, only a strictly newer `updated` overwrites, an equal date keeps local (tie), an older date is skipped (stale), and an occupied ID whose title differs is reported as a conflict rather than overwritten. This is not a backup scheme: git is. export exists for interop and migration, and dates are day-precision, so same-day changes stay local and cross-machine sync still needs review.

JSONL export includes deferred issues by default and still applies explicit filters such as `--status` and `--label`. It writes both `deferred` and `defer-until`. When a newer record omits both fields, import keeps the local deferral. If either field is supplied with a non-null value, import replaces the deferral and defaults the other field to `false` or `""`. To clear a deferral, send `"deferred": false, "defer-until": ""`.

`issues defer` hides an issue from next without calling it abandoned. deferred is not blocked: blocked means an open dependency exists, deferred means a human asked for silence, and the two stay separable. Without --until the issue is deferred until `issues undefer`; with --until it wakes up on its own, because `now >= defer-until` counts as due and the check runs on every read, so no file is rewritten and there is no background task. Dates use day precision (YYYY-MM-DD), so the wake-up is at local midnight and a defer-until equal to today is already due. `--until` accepts YYYY-MM-DD, `+Nd`, `+Nw` or `tomorrow`; anything else errors before any write. This is not a status: the issue stays open and state is derived at read time. `list` and `next` hide deferred issues by default; `list --include-deferred` shows them, and `issues stats` counts them in a `deferred` bucket that never overlaps blocked.

## Filtering & Sorting

```bash
# Filter by status (default: open)
issues list --status all
issues list --status closed

# Filter by priority
issues list --priority critical

# Filter by label (OR logic)
issues list --label bug --label auth

# Sort (default: priority desc, then ID asc)
issues list --sort updated
issues list --sort created

# Output formats
issues list --format table   # human-readable (default)
issues list --format json    # machine-readable
issues list --format ids     # space-separated IDs for scripting
```

## Relations & Dependencies

```bash
# Issue 1 blocks issue 2
issues relate 1 blocks 2

# Show dependency graph
issues graph --open-only

# Output:
# #1  Fix auth [open, critical]
# └── blocks:
#     #2  Login bug [open, high]
```

Relation types: `blocks`, `depends-on`, `related-to`, `duplicates`.

`issues close` and `issues done` warn about open blockers: outside a terminal they refuse unless `--force` is passed, on a terminal they ask for confirmation. `issues batch close` changes nothing while any matching issue has open blockers unless `--force` is used.

## AI Agent Integration

git-issues is designed to work as the task management layer for AI coding agents. The `.issues/.agent.md` file (generated by `issues init`) provides agents with the schema and recommended workflow.

**Recommended agent workflow:**
```bash
issues next                    # find next actionable issue
issues claim <id>              # mark as in-progress
# ... agent does the work ...
issues done <id>               # close when finished
```

All commands support `--format json` for machine-readable output.

## Import from GitHub

Migrate existing GitHub issues using the `gh` CLI:

```bash
issues init

gh issue list --state open --json number,title,body,labels --limit 500 | \
  jq -c '.[]' | while read -r issue; do
    title=$(echo "$issue" | jq -r '.title')
    body=$(echo "$issue" | jq -r '.body // ""')
    labels=$(echo "$issue" | jq -r '[.labels[].name] | join(",")')
    if [ -n "$labels" ]; then
      issues new --title "$title" --body "$body" --label "$labels"
    else
      issues new --title "$title" --body "$body"
    fi
  done
```

## Working with Git Worktrees

git-issues works in multi-worktree setups. One rule to remember:

> **New issues: only on `main`.** Updating existing issues (claim, done, set): any branch.

This prevents ID collisions from parallel `issues new`. Additional tips:

- **Claim before working** — `issues claim <id>` prevents two worktrees from modifying the same issue
- **Only modify your claimed issue** from a feature branch
- **Run `issues check --fix` after merging** — repairs any broken relations

Chain: IDs stay plain integers (0001, 0002, …): sortability and readability beat hash IDs, and an unreadable ID is worse than a merge conflict. The ID is the filename prefix and are never reused, so `issues check` is the merge gate: it reports every duplicate ID and names each file. `issues check --fix` does not resolve duplicates, because which file to renumber (and every relation pointing at it) is a human decision. `issues new --id N` is the escape hatch for parallel branches: it refuses an occupied ID instead of writing a second file with the same number, and it never rebases automatically. Run `issues check` immediately after merging, before the next `issues new`.

## Configuration

`.issues/.config.yml`:

```yaml
default_priority: medium
auto_stage: true
labels:
  - bug
  - feature
  - auth
  - security
  - docs
```

- `default_priority`: Used when creating issues without `--priority`
- `auto_stage`: Automatically `git add` issue files on every change
- `labels`: Predefined label list (informational, not enforced)

## Claude Code Integration

git-issues ships with a [Claude Code](https://claude.com/claude-code) skill that teaches the agent to use git-issues as its **sole task management system** — replacing Claude's built-in `TaskCreate`/`TaskUpdate` tools entirely.

### What the skill does

- Makes `/git-issues` available as a slash command in Claude Code
- Auto-activates when Claude detects task-management context (planning, creating tasks, tracking progress)
- Enforces the **Iron Workflow**: pick → claim → branch → implement → done → merge
- Requires comprehensive issue bodies with context, success criteria, and implementation details
- Maps every `TaskCreate`/`TaskUpdate` instinct to the equivalent `git-issues` command

### Install the skill

```bash
# Option 1: Plugin (recommended — auto-updates)
/plugin marketplace add steviee/git-issues
/plugin install git-issues

# Option 2: Install script (manual)
./claude-skill/install.sh

# Option 3: Manual copy
mkdir -p ~/.claude/skills/git-issues
cp skills/git-issues/SKILL.md ~/.claude/skills/git-issues/SKILL.md
```

The plugin method is recommended because it pulls updates automatically when the skill is improved.

### How it works with `.agent.md`

The skill is **complementary** to the `.agent.md` file generated by `git-issues init`:

| File | Purpose |
|------|---------|
| `.issues/.agent.md` | **Command reference** — schema, commands, basic workflow (auto-generated, project-local) |
| Skill (`/git-issues`) | **Behavioral rules** — quality standards, creation protocol, recovery patterns (installed via plugin or `~/.claude/skills/`) |

`.agent.md` tells the agent *what commands exist*. The skill tells the agent *how to use them well*.

---

## Development

```bash
make build    # build binary
make test     # run tests
make fmt-check # fail on gofmt drift (tracked .go files)
make lint     # fmt-check + go vet + golangci-lint (v2)
make qlty     # qlty check --all; fails on high/critical only
make install  # install to /usr/local/bin
```

## Release

This tool is **pre-release**: there are no git tags, so `@latest` tracks `main`.

- `go install github.com/steviee/git-issues/cmd/issues@latest` resolves to a pseudo-version: no pinning, no rollback, no way to say "1.0". That is accepted for now, not a stable contract.
- `make build` still names the build: it injects the version via `-X`, falling back to the short commit hash when no tag exists, so `issues --version` reports which commit a binary came from.
- Pin a specific build by commit: `go install github.com/steviee/git-issues/cmd/issues@<sha>`.

There is no CHANGELOG and no release checklist, because there are no releases to note. The first `vX.Y.Z` tag is the point where a CHANGELOG and a tag-driven Release section become required; until then, do not expect `@latest` to be reproducible.

## License

MIT
