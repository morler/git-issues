---
id: 45
title: Add issues orphans to surface commits that reference open issues
status: closed
priority: high
labels:
    - enhancement
    - from-beads
    - batch-1
    - cli
relations:
    related-to:
        - 61
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 来源
beads 的 bd orphans：扫描 commit message 中引用的 issue，找出仍为 open/in_progress 的，提示实现已完成但未正式关闭。beads 这是为弥补「数据在 Dolt、引用在 git」而做的缝合；本项目 issue 本身就在 git 中，实现更干净。

## 背景
本项目的 commit 约定是 ref #ID（见 skills/git-issues/SKILL.md 的 CRITICAL RULES 第 4 条），但目前没有任何命令把 commit 引用和 issue 状态对账。

## 实现步骤
1. 新建 cmd/orphans.go，在 init 中 rootCmd.AddCommand(orphansCmd)。
2. 调用 git log 一次性取数据，格式使用 --format=%H%x1f%s%x1f%b%x1e，避免逐条启动 git。
3. 用正则只解析显式引用：(?i)\b(?:refs?|refs|closes?|fixes?|resolves?)\s*#?(\d+)。不要解析裸数字或任意 #N，避免把无关文本当引用。
4. 用 issue.LoadAll 建 map，收集引用过且状态为 open 或 in-progress 的 ID；同一 ID 只输出一次并列出最早/最新一次引用。
5. 文本输出格式：#ID title [status] ← <shortsha> date subject。
6. 增加 --format json，输出 [{id,title,status,commits:[{sha,date,subject}]}]。
7. 只读实现，不提供 --fix；关闭仍走 issues done，保留人的判断。
8. 空结果输出 "No orphaned issues."，与 cmd/workflow.go 的 blocked 一致。

## 涉及文件
- cmd/orphans.go（新增）
- cmd/orphans_cli_test.go（新增）
- README.md 与 .issues/.agent.md 命令表（更新）

## 验收标准
- [ ] 在含 ref #12 提交且 #12 仍 open 的仓库里，issues orphans 列出 #12 与对应 commit。
- [ ] 关闭 #12 后不再列出。
- [ ] 无显式 ref 的 commit 不产生条目。
- [ ] --format json 可被 jq 解析，空结果输出 [] 而不是 null。
- [ ] 不在 git 仓库内运行时给出清晰错误。

## 测试
- 构造临时 git 仓库与 .issues 目录，提交包含 ref #1 / closes #2 / 无引用的三种 message，断言输出集合。

## 风险
- git log 在超大仓库上可能慢；先只取 --no-merges，必要时再加 --since。
- commit message 里的 ID 可能指向其他项目，文档注明这是启发式检查。

## Note 2026-12-03

Closed: `issues orphans [--format F]` lists open or in-progress issues that commit messages explicitly reference, surfacing work that landed without a formal close. One `git log --no-merges --date=short --format=%H%x1f%ad%x1f%s%x1f%b%x1e` call feeds the whole scan; records are split on the record separator and parsed from four unit-separated fields, so no per-commit git process is spawned. References come from `(?i)\b(?:refs?|closes?|fixes?|resolves?):?\s*#?(\d+)\b` evaluated against both the subject and the body (the bodies in this repo carry their own `ref #N`, so scanning subject only would have missed them). A bare `#N` is deliberately not a reference. The scan is joined against issue.LoadAll and each still-open ID is reported once, ordered by ID, with its commits sorted oldest first so the last entry is the most recent reference. Text output is `#ID title [status] ← <shortsha> date subject` with `    ↑` continuation lines; `--format json` emits `[{id,title,status,commits:[{sha,date,subject}]}]` and `[]` when nothing matches. Empty text output is `No orphaned issues.`, outside a git repository it errors with the git message, and an unknown format is rejected. Read-only: there is no --fix, because whether a reference means the work is done is a human judgement; close issues with `issues done`. Verified in a temp repo with `ref #1`, a body `fixes #2`, `closes #3`, an unreferenced commit and a bare `#1`: only the explicit references were listed, closing #1 removed it, `jq` read the JSON, and the real repo lists #18/#61/#62. README and `.issues/.agent.md` are updated. This is a heuristic: an ID may point at another project.
