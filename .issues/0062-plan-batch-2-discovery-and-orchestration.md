---
id: 62
title: 'Plan: batch 2 — discovery and orchestration commands'
status: closed
priority: medium
labels:
    - plan
    - from-beads
    - batch-2
relations:
    depends-on:
        - 61
    related-to:
        - 52
        - 53
        - 54
        - 55
        - 56
        - 57
        - 64
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 目标
在第一批稳定后，引入提升「发现与编排」能力的 6 项。多数为 M 级。

## 步骤
| 顺序 | Issue | 内容 | 前置 |
| --- | --- | --- | --- |
| 1 | #54 | done 后提示新解锁项，可 --claim-next（先抽出 ready 判定函数） | 无 |
| 2 | #53 | stale --days N | 无 |
| 3 | #57 | prime：会话启动一屏上下文 | #48（复用统计） |
| 4 | #55 | find-duplicates：机械 Jaccard，纯本地 | 无 |
| 5 | #56 | graph --layers 拓扑分层 + --dot | #47 |
| 6 | #52 | export/import JSONL upsert | 无 |

## 顺序理由
- #54 先做，因为要重构 next 的候选判定，越早越省后续冲突。
- #52 放最后：日期精度只有天，同日冲突策略需与 #60 一起定，先跑通再定规则。
- #56 依赖 #47 的环检测，避免分层时遇到环无法报告。

## 完成定义
- [ ] 6 个步骤 closed。
- [ ] 每个新命令都有 *_cli_test.go 覆盖。
- [ ] 文档同步。

## Note 2026-12-03

Closed: all six batch-2 steps are closed — #54 suggest/claim next, #53 stale, #57 prime, #55 find-duplicates, #56 graph layers/DOT and #52 export/import — each landed as its own commit with a ## Note recorded before issues done. The completion-definition audit found two real gaps. First, #56 shipped only unit tests over printLayers/printDOT; nothing exercised the flags through the command. cmd/graph_layers_cli_test.go now covers --layers on a chain (Layer 0 #1/#5, Layer 1 #2, Layer 2 #4, no cycle line), a diamond join printed once in Layer 2, a pure cycle reported once as Cycle: #1 #2 with no Layer 0, --layers --root 2 limiting to the #2 subtree, --layers --open-only dropping closed #3, --layers --dot rejected with --layers and --dot are mutually exclusive before any load, --dot output with balanced braces and a single n1 -> n2 edge, --dot --root 2 hiding #1/#3, and both flags on an empty repo printing nothing. Verified all six commands have *_cli_test.go: batch, claim, show and stale included, so the earlier 'no CLI test' hits were grep-anchor noise, not gaps. Second, README and .issues/.agent.md never gained export/import, and SKILL.md's Quick Reference lacked note and board. All three now list every runnable command: `issues --help` minus issues/completion/help yields no missing entry in README, .agent.md or SKILL.md. The first export paragraph was inserted inside the Relations section by mistake; it now follows the Other table, and .agent.md no longer claims --relate is not a flag. Docs state export is for interop and migration, not backup: git is. Verified: make fmt-check, make lint (go vet + golangci-lint, 0 issues), go test ./... and issues check (No problems found, database consistent) all pass.
