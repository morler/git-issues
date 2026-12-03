---
id: 53
title: Add issues stale to list issues not updated in N days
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
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 来源
beads 的 bd stale --days 30，用于找出 in_progress 但长期无活动、以及被遗忘的 open issue。

## 背景
本项目有 updated 字段（YYYY-MM-DD），list --sort updated 已存在，但没有「多久没动」的筛选。

## 实现步骤
1. 新建 cmd/stale.go：issues stale [--days N]，默认 30。
2. 只用日期精度：把 updated 解析为 time.Date（2006-01-02），与 time.Now() 的当日零点比较天数差。
3. 默认只考虑 open 与 in-progress；--status 可覆盖（支持 all）。
4. 输出按 updated 升序（最久未动在前），复用现有表格渲染。
5. --format json 输出与 list 一致的结构。
6. 参数校验：--days 必须大于 0。
7. 不修改任何文件。

## 涉及文件
- cmd/stale.go（新增）
- cmd/stale_cli_test.go（新增）
- README.md、.issues/.agent.md

## 验收标准
- [ ] 把某个 issue 的 updated 改成 60 天前，issues stale --days 30 列出它。
- [ ] 最近更新的 issue 不出现。
- [ ] --status all 包含 closed。
- [ ] --days 0 报错。
- [ ] 无匹配时输出清晰提示。

## 测试
- 固定 now 通过可注入的时钟或直接构造日期字符串断言边界（恰好 30 天）。

## 注意
不要引入 defer/贪睡语义，那是 b3_defer 的范围。

## Note 2026-12-03

Closed: `issues stale [--days N] [--status S] [--format text|json]` finds issues that have gone quiet. updated has day precision only, so both sides are reduced to midnight and the comparison is between calendar dates: an issue is stale when today minus updated is at least --days. A late-evening update therefore is not counted as idle for part of a day, and an issue at exactly N days is included. --days defaults to 30 and must be greater than 0; one issue with a malformed date is warned about and skipped rather than aborting the scan, because that is a data defect for issues check. The default set is open and in-progress; --status overrides it with a single status or all. Output is oldest first (tie-broken by ID) and reuses the list table via printTable. --format json mirrors list: fixed Issue fields, [] not null when empty. Text with no matches prints "No stale issues found (not updated in N+ days)." No defer or snooze semantics: that is #59 scope. Read-only: no writes, no staging. The clock is the injectable package-level staleNow var, so tests assert the day boundary at a fixed date instead of depending on when the suite runs. Verified in a temp repo with a 60-day-old open issue, a 30-day-old in-progress one, a recent open one, and 60-day-old closed and wontfix ones: the default lists the 60-day and 30-day pending issues and excludes the recent and closed; --days 30 --status all adds the closed and wontfix; --status closed lists only that; --days 365 prints the no-match message; --days 0, an unknown status and an unknown format error before any load; jq reads [1,3]; an empty repo prints the no-match message and []. The real repo reports no stale issues at 30 days. README, .issues/.agent.md and the skill Quick Reference are updated.
