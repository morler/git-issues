---
id: 63
title: 'Plan: batch 3 — design decisions before code'
status: closed
priority: low
labels:
    - plan
    - from-beads
    - batch-3
    - design
relations:
    related-to:
        - 58
        - 59
        - 60
        - 64
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 目标
三项需要先做设计决策的结构性变更。默认不排期，先形成结论再决定是否落地代码。

## 条目
- #58 parent / children / epic：候选方案 A（新增 parent int 字段）vs B（用 depends-on）vs C（label）。倾向 A，但需维护者确认是否值得扩大 schema。
- #59 defer-until：把「先放着」从 wontfix/open 中解耦；只做读取时判断，不写后台任务。
- #60 ID 并发冲突：A（new --id 显式且检测冲突）到 D（保持现状 + 强化文档）四个方案的决策记录。

## 处理方式
每项允许结论为「不引入」；要求在该 issue 正文写下结论与理由，再关闭。

## 完成定义
- [ ] 三项各自有书面结论。
- [ ] 若落地，代码、测试、文档齐全；若不落地，#60 的决策同步进 README 的 worktree 章节。

## Note 2026-12-03

Closed: all three design items have a written conclusion and each landed as its own commit. #58: not introducing parent/children/epic. Schema stays four relations; parent would add a fifth structural field and a close gate, the maintainer confirmation the issue requires has not happened, no issue needs sub-tasks, and depends-on plus labels already cover order and grouping. Revisit when an issue lists three or more independently closable sub-tasks. #59: defer-until landed. `issues defer <id> [--until DATE] [--reason TEXT]` and `issues undefer <id>` hide work without calling it abandoned. deferred is not blocked and not a status: Deferred bool and DeferUntil string are optional omitempty keys, the issue stays open and state is derived at read time. A dated defer clears the permanent flag and vice versa, so there is one source of truth. Wake-up is read-only: now >= defer-until counts as due on every read and is never written back, so no background task and no file rewrite; day precision means a defer-until equal to today is already due. next and list hide deferred by default, list has --include-deferred, stats counts deferred separately from blocked, and a malformed date is a check error while the issue stays visible. #60: option A. IDs stay plain integers and are never reused; `issues new --id N` refuses 0, negatives and an occupied ID (including an ID that exists only as a corrupted file) before any write, and does not rebase automatically. check keeps duplicate-ID detection unchanged and --fix still does not resolve duplicates, because renumbering is a human decision. B/C break the numeric []int contract and force a full migration for no capability the project needs; D keeps only the post-merge report. Docs: README, .issues/.agent.md and the skill Quick Reference state all three decisions, including that deferred is not blocked and the habit of running issues check immediately after merging, before the next issues new. Verified: make fmt-check, make lint (go vet + golangci-lint, 0 issues), go test ./... and issues check (No problems found, database consistent) all pass; #58, #59 and #60 are closed with a ## Note each and their own commit.
