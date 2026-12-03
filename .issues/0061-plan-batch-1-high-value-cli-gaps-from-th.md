---
id: 61
title: 'Plan: batch 1 — high-value CLI gaps from the beads comparison'
status: closed
priority: high
labels:
    - plan
    - from-beads
    - batch-1
relations:
    blocks:
        - 62
    related-to:
        - 45
        - 46
        - 47
        - 48
        - 49
        - 50
        - 51
        - 64
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 目标
补齐与 beads 对比后评为「最高性价比」的 7 项能力（全部为 S 级、改动局限在 cmd/ 与 internal/issue）。

## 步骤（按建议执行顺序）
| 顺序 | Issue | 内容 |
| --- | --- | --- |
| 1 | #47 | relate 写入前拒绝成环 + check 报告环（先修缺陷，后续 graph/next 才能信任图） |
| 2 | #46 | note 追加命令（agent 写回的最小入口） |
| 3 | #45 | orphans：扫描 git log 中引用 issue 编号但未关闭的项 |
| 4 | #48 | stats：状态/优先级/label 分组统计 |
| 5 | #49 | list 新过滤旗标 + new 的 --body-file/-/--silent |
| 6 | #50 | history：单 issue 的 git log 包装 |
| 7 | #51 | version：cobra Version + ldflags（#35 可直接落地） |

## 执行约束
- 每个步骤独立提交，先跑 go test ./...，提交前跑 qlty check。
- #47 必须先于 #56（graph --layers 依赖环检测函数）。
- 不改变现有命令的默认输出；新增行为一律走新旗标。

## 完成定义
- [ ] 7 个步骤全部 closed 且 done 记录在各自 issue。
- [ ] README 与 .issues/.agent.md 的命令清单同步更新。
- [ ] issues check --fix 通过。

## Note 2026-12-03

Closed: all seven batch-1 steps are closed — #47 cycle detection, #46 note, #45 orphans, #48 stats, #49 list filters plus new --body-file/--silent, #50 history and #51 version — each landed as its own commit and recorded a ## Note before issues done. The completion-definition audit found one real gap: README's command table and .issues/.agent.md were missing stats and version (and the agent list also lacked edit, reopen, unrelate and labels), so the claim that docs were synced was wrong. Both files now list every project command; the only help entries not documented are the binary name and cobra's built-in completion/help, which this repo does not own. `issues check --fix` reports No problems found. Verified: `go run ./cmd/issues --help` command set minus issues/completion/help has no missing entry in README or .agent.md; make fmt-check, make lint (go vet + golangci-lint, 0 issues) and go test ./... pass. The stated ordering constraint held: #47 landed before #56, which is still blocked by #47 until batch 2 starts. #62 stays blocked by #61 until this close, and unblocks now.
