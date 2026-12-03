---
id: 48
title: Add issues stats with status, priority and label breakdowns
status: open
priority: high
labels:
    - enhancement
    - from-beads
    - batch-1
    - cli
relations:
    blocks:
        - 57
    related-to:
        - 61
created: "2026-12-03"
updated: "2026-12-03"
---

## 来源
beads 的 bd status（按状态计数、ready 数、最近活动）与 bd count --by-status/--by-priority/--by-label。

## 背景
.issues/ 现有 44 个 issue：41 closed、1 open、1 in-progress、1 wontfix（93% 已关闭），但没有任何命令能看到这个分布。labels 命令只统计标签频率，且按 count 排序（cmd/labels.go:45-60）。

## 实现步骤
1. 新建 cmd/stats.go：issues stats。
2. 一次 issue.LoadAll，计算：
   - Total 与已关闭比例；
   - 按 status 计数（含 0 值状态，固定顺序 open、in-progress、closed、wontfix）；
   - 按 priority 计数（固定顺序 critical、high、medium、low，用 issue.PriorityRank 排序）；
   - 按 label 计数 Top N（--label-limit，默认 10，0 表示全部）；
   - Ready：复用 next 的候选判定（open 或 in-progress 且没有 open/in-progress 依赖）——若 b2_suggest_next 先完成，改用抽出的 internal/issue 函数；
   - Blocked：被未关闭依赖挡住的数量。
3. 文本输出用现有 printTable 风格的分组小表；不要引入新渲染库。
4. --format json 输出固定字段名：total、by_status、by_priority、by_label、ready、blocked。
5. 不修改任何文件，不自动 stage。

## 涉及文件
- cmd/stats.go（新增）
- cmd/stats_cli_test.go（新增）
- README.md、.issues/.agent.md

## 验收标准
- [ ] 在空 .issues 上输出全 0，不 panic，不输出 null。
- [ ] 计数总和等于 issue 文件数。
- [ ] json 字段稳定，可直接被 jq 消费。
- [ ] --label-limit 1 只输出最常见的标签。

## 测试
- 构造 5 个不同状态/优先级/标签的 issue，断言各分组计数与 ready/blocked。

## 注意
不要把这个命令做成 dashboard，也不要做趋势图；git log 才是历史。
