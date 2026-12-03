---
id: 54
title: Show newly unblocked issues after done and optionally claim the next one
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
beads 的 bd close --suggest-next 与 --claim-next。

## 背景
cmd/next.go:47 已有完整的候选判定（open 或 in-progress 且没有 open/in-progress 依赖）与排序（优先级降序、ID 升序）。关闭一个 issue 后，最需要知道的正是「这解锁了谁」。

## 实现步骤
1. 先把 next 的候选判定抽成 internal/issue 中的函数，例如 ReadyIssues(issues []*Issue) []*Issue 与 BlockedBy(issues []*Issue, iss *Issue) []int，cmd/next.go 改为调用它，行为不变（加测试锁定）。
2. cmd/close.go 与 cmd/workflow.go 的 doneCmd 增加：
   - --suggest-next：关闭后计算「关闭前被本 issue 的 depends-on 挡住、关闭后变为 ready」的集合，打印 "Unblocked: #N title"。
   - --claim-next：在 --suggest-next 的基础上把第一个候选置为 in-progress（复用 claim 的写入路径），打印 "Claimed: #N title"。
3. 两者互斥时的行为：--claim-next 隐含 --suggest-next，不要报错。
4. --force 关闭时同样计算，不做特殊处理。
5. 输出保持一行一条，便于 agent 解析。

## 涉及文件
- internal/issue/ready.go（可选新增）或 internal/issue/issue.go
- cmd/next.go
- cmd/close.go、cmd/workflow.go
- 对应 *_test.go

## 验收标准
- [ ] #1 blocks #2，关闭 #1 后 issues done 1 --suggest-next 输出 #2 已解锁。
- [ ] --claim-next 后 #2 状态为 in-progress。
- [ ] 没有新解锁时不输出空行或误导性文案。
- [ ] issues next 行为与重构前完全一致（现有 next_cli_test.go 全绿）。

## 测试
- 复用 next_cli_test.go 的 fixture，增加 close 后的解锁断言。

## 注意
不要自动 commit，也不要自动关闭父 issue。
