---
id: 53
title: Add issues stale to list issues not updated in N days
status: open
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
