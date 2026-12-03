---
id: 62
title: 'Plan: batch 2 — discovery and orchestration commands'
status: open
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
