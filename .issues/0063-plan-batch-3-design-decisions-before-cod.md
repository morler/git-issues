---
id: 63
title: 'Plan: batch 3 — design decisions before code'
status: open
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
