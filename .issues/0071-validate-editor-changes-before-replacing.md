---
id: 71
title: Validate editor changes before replacing the stored issue
status: closed
priority: medium
labels:
    - bug
    - refactor
relations:
    related-to:
        - 23
        - 29
created: "2026-12-03"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 核实结果

质量快照 q_3bddf8529b9550c2 标记 edit 长方法。真正的行为缺口在 cmd/edit.go:50–104：编辑器直接修改存储文件，解析或常规字段校验失败后返回错误却保留无效内容。TestEditRejectsEmptyTitle 和 TestEditRejectsUnparsableEditorOutput 明确断言无效内容仍在磁盘；只有 ID 变更路径做了恢复。

## 修复计划与验收

1. 将取稿、启动编辑器、校验和关系同步拆成清晰的阶段；优先在独立草稿校验成功后才保存正式文件，并让错误清楚说明如何保留或找回草稿。避免仅减少代码行数。
2. 更新现有 CLI 测试：解析失败、字段无效、ID 不符、编辑器写后失败时原文件字节、相关 issue 与索引不变；合法编辑正常保存、同步和暂存。

修复后运行适用的定向 Go 测试、`go test ./...` 和 `issues check`。
