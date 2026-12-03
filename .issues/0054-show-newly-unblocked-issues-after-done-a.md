---
id: 54
title: Show newly unblocked issues after done and optionally claim the next one
status: closed
priority: medium
labels:
    - enhancement
    - from-beads
    - batch-2
    - cli
relations:
    related-to:
        - 62
        - 70
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 来源
beads 的 bd close --suggest-next 与 --claim-next。

## 背景
cmd/next.go:47 已有完整的候选判定（open 或 in-progress 且没有 open/in-progress 依赖）与排序（优先级降序、ID 升序）。关闭一个 issue 后，最需要知道的正是「这解锁了谁」。

## 实现步骤
1. 先把 next 的候选判定抽成 internal/issue 中的函数，例如 ReadyIssues(issues []*Issue) []*Issue 与 BlockedBy(issues []*Issue, iss *Issue) []int，cmd/next.go 改为调用它，行为不变（加测试锁定）。
2. cmd/close.go 与 cmd/workflow.go 的 doneCmd 增加：
   - --suggest-next：关闭后计算「关闭前被本 issue 的 depends-on 挡住、关闭后变为 ready」的集合，打印 "Unblocked: #N title"。
   - --claim-next：在 --suggest-next 的基础上把第一个候选置为 in-progress（复用 claim 的写入路径），打印 "Claimed: #N title"。
3. 两者互斥时的行为：--claim-next 隐含 --suggest-next，不要报错。
4. --force 关闭时同样计算，不做特殊处理。
5. 输出保持一行一条，便于 agent 解析。

## 涉及文件
- internal/issue/ready.go（可选新增）或 internal/issue/issue.go
- cmd/next.go
- cmd/close.go、cmd/workflow.go
- 对应 *_test.go

## 验收标准
- [ ] #1 blocks #2，关闭 #1 后 issues done 1 --suggest-next 输出 #2 已解锁。
- [ ] --claim-next 后 #2 状态为 in-progress。
- [ ] 没有新解锁时不输出空行或误导性文案。
- [ ] issues next 行为与重构前完全一致（现有 next_cli_test.go 全绿）。

## 测试
- 复用 next_cli_test.go 的 fixture，增加 close 后的解锁断言。

## 注意
不要自动 commit，也不要自动关闭父 issue。

## Note 2026-12-03

Closed: `issues close <id>` and `issues done <id>` gain --suggest-next and --claim-next. The candidate rule moved out of cmd/next.go into internal/issue/ready.go as IsReady, BlockedBy, ReadyIssues and UnblockedBy, so next, stats and the post-close suggestion share one definition and cannot drift. next and stats now call issue.IsReady; the local isReady copy is deleted, and next_cli_test.go stays green, so the refactor is behavior-preserving. The unblocked set is computed after the close is saved: before it, every issue that listed the closed ID in DependsOn was blocked by it; after, the ready ones are exactly what this close unlocked. Issues that also depend on other open work stay blocked and are not printed, because claiming them would break the ready rule. A dangling target is not a blocker, matching the orphan policy: check reports it, and hiding work behind it would be wrong. --claim-next implies --suggest-next, so the combination is accepted rather than refused; only the first candidate is claimed and the rest are still reported. The claim path mirrors issues claim: status becomes in-progress, any closed date is cleared, the file is written without stamping updated, and it is staged only when auto_stage is on. --force closes are treated identically. Output is one line per entry ("Closed: #N", "Unblocked: #N title", "Claimed: #N title") for agent parsing, and an empty unlocked set prints nothing rather than a blank or misleading line. Read-only when no flag is given: the default output is unchanged. No auto-commit and no auto-close of a parent: the issue forbids both, and #58 owns parent/children. Note: the working-tree issue #54 body is the only .issues change committed here, alongside the code, per the repo rule; no git commit is created by the command itself. Verified in a temp repo with 1 blocks 2 and 3 and 2/3 blocks 4: `issues done 1 --suggest-next` printed Unblocked: #2/#3 and left #2 open; `issues done 1 --claim-next` claimed #2 and still listed #3; `issues done 2 --claim-next` printed only Done: #2 because #4 still depended on open #3; `issues done 3 --suggest-next` then printed Unblocked: #4; `issues done 1 --suggest-next` with nothing unlocked printed only Done: #1; `--force --suggest-next` computed the set the same way; relations stayed bidirectional and check stayed clean; staged files contained both the closed and the claimed issue with auto_stage on. go test ./... passes, including new table tests for IsReady, BlockedBy, ReadyIssues and UnblockedBy plus close/done CLI cases. make fmt-check and make lint (go vet + golangci-lint, 0 issues) pass. README and .issues/.agent.md are updated.
