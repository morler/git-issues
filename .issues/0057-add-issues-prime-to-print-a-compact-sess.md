---
id: 57
title: Add issues prime to print a compact session-start context
status: closed
priority: medium
labels:
    - enhancement
    - from-beads
    - batch-2
    - cli
relations:
    depends-on:
        - 48
    related-to:
        - 62
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 来源
beads 的 bd prime（每次动态输出当前工作流上下文，支持裁剪）与 bd onboard（把 minimal snippet 写进 agent 指令文件）。

## 背景
cmd/init.go:134 把 agentMD 一次性写入 .issues/.agent.md，之后永不更新，内容会随命令演进过期（例如 README 已提到的新命令）。AGENTS.md 要求会话开始先读 .agent.md、再跑 issues next 与 issues blocked，这是两次调用。

## 实现步骤
1. 新建 cmd/prime.go：issues prime，固定输出（目标 40 行以内）：
   - 一行 schema 摘要（状态与优先级取值）；
   - Next：复用 next 的候选判定，输出 1 条；
   - Ready 数量、Blocked 数量（各一行）；
   - 按状态的计数摘要（复用 b1_stats 的计算，若尚未实现则内联同样的逻辑）；
   - 「工作流三步」提醒（next → claim → done）；
   - 结尾一行：完整上下文见 .issues/.agent.md。
2. 增加 --format json，输出 {next, ready_count, blocked_count, by_status}。
3. 增加 --max-lines N（默认 40）用于手动裁剪；超出时截断并提示。
4. 不读取 .issues/.agent.md 的内容，不做记忆系统。
5. 不在输出里嵌入整份文档。

## 涉及文件
- cmd/prime.go（新增）
- cmd/prime_cli_test.go（新增）
- README.md
- .issues/.agent.md、skills/git-issues/SKILL.md（加一句建议在 SessionStart 跑 issues prime）

## 验收标准
- [ ] 在任意 .issues 仓库运行输出稳定、无随机顺序。
- [ ] 空 .issues 时 Next 段显示没有可执行项而不是报错。
- [ ] --format json 可被 jq 解析。
- [ ] 输出行数不超过 --max-lines（含截断提示）。

## 测试
- 固定 fixture 断言关键行；JSON 断言字段存在。

## 注意
不要做成「自动注入 hook」；本项目不含安装 hook 的能力，这属于使用者自己的配置。

## Note 2026-12-03

Closed: `issues prime [--max-lines N] [--format text|json]` prints a compact session-start context in under 40 lines by default: a schema line naming the status and priority values, Next (one issue), Ready and Blocked counts, status counts, the three-step workflow (next -> claim -> done) and a closing pointer to .issues/.agent.md. The output is fixed, not generated: the same database always gives the same lines, and two runs are byte-identical. Next, Ready and Blocked reuse next's rule through issue.ReadyIssues and sortIssues, and the counts reuse stats through buildStats, so prime cannot drift from either command. An empty or fully-blocked database prints "No actionable issues found." instead of erroring or a placeholder #0. --format json emits fixed fields {next, ready_count, blocked_count, by_status}; next is null when there is no candidate, and the counts are always numbers, never null. There is no by_label, because labels are list's concern. --max-lines defaults to 40, must be >= 0, applies to text only (truncating JSON would produce a document jq cannot read), and when it cuts output the last line says `truncated; run issues prime --max-lines 0` so the total still fits; 0 means no limit. Unknown formats and negative --max-lines are rejected before any load. This fixes the .agent.md staleness the issue names: prime reads nothing from that file and embeds no documentation, so command changes cannot make it lie; it only points at the file for the full context. No memory system and no hook: wiring prime into a SessionStart is the caller's own configuration, and this repo does not install hooks. Read-only: no files are modified or staged. Verified in temp repos: chain 1 blocks 2 blocks 3 plus lone #4 and closed #5 gave Ready 2 Blocked 2, status open 3 / in-progress 1 / closed 1 / wontfix 0, and Next #4 Lone [open, critical]; the same repo twice produced identical output; an empty repo printed no "No actionable issues found." with zeros and JSON next null; a hand-built 1 <-> 2 cycle printed no next with Blocked 2 rather than looping; --max-lines 8/10/12 each stayed within the cap with the truncation hint; --max-lines 0 was full; --format json parsed with jq; --format yaml, --max-lines -1 and a positional argument errored; git status and HEAD were unchanged after both modes. make fmt-check and make lint (go vet + golangci-lint, 0 issues) pass; go test ./... passes with new table tests for buildPrime, primeLines and the CLI flags. README, .issues/.agent.md and the skill Quick Reference recommend running issues prime at SessionStart.
