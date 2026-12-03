---
id: 59
title: Add defer-until snooze field excluded from next until due
status: open
priority: low
labels:
    - enhancement
    - from-beads
    - batch-3
    - design
relations:
    related-to:
        - 63
created: "2026-12-03"
updated: "2026-12-03"
---

## 来源
beads 的 bd defer：无日期 = 永久冰盒（直到 undefer），带 --until = 到点自动唤醒；与 blocked（有依赖）、closed（终态）语义分明。

## 背景
本项目状态只有 open|in-progress|closed|wontfix。想「先放着」只能 wontfix（会被当成放弃）或留 open（污染 next）。日期精度只有 YYYY-MM-DD（internal/issue/issue.go:173），不要引入时间戳。

## 实现步骤
1. internal/issue/issue.go 增加 DeferUntil string `yaml:"defer-until,omitempty"`（YYYY-MM-DD）。
2. 新增 issues defer <id> [--until DATE] [--reason TEXT]：
   - 无 --until 时写入哨兵值或单独字段 Deferred bool；倾向 defer-until: "9999-12-31" 之外的显式 Deferred bool，避免魔法日期。
   - --reason 追加到 body（复用 b1_note 的追加格式）。
3. 新增 issues undefer <id> 清除。
4. next 与 list 默认排除 defer-until 未到期与 Deferred 的项；list 增加 --include-deferred。
5. "到点自动唤醒" 的实现：只做读取时判断（now >= defer-until 视为 open），不写盘改文件，避免后台任务。
6. stats 增加 deferred 计数。
7. 校验 --until 只能是 YYYY-MM-DD 或相对短语（+1d、+2w、tomorrow），解析后存储为日期。

## 涉及文件
- internal/issue/issue.go
- cmd/defer.go（新增）、cmd/undefer.go（新增）
- cmd/next.go、cmd/list.go、cmd/stats.go（若已存在）
- 文档与测试

## 验收标准
- [ ] defer 后 next 不再选中该 issue。
- [ ] --until 设为昨天后 next 重新选中，且文件内容未被自动改写。
- [ ] undefer 后立即恢复。
- [ ] --until 格式非法时报错。
- [ ] list --include-deferred 可见。

## 风险
状态语义变复杂（open 但被隐藏）。必须在 .agent.md 写清楚：「deferred 不是 blocked」。建议先确认使用场景。
