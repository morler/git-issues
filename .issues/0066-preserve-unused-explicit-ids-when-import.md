---
id: 66
title: Preserve unused explicit IDs when importing JSONL
status: closed
priority: high
labels:
    - bug
    - cli
relations:
    related-to:
        - 52
        - 60
created: "2026-12-03"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 核实结果

临时库已有 #1，导入 id=42 的普通 JSONL 记录，实际显示 Created #2。cmd/import.go:166–181 无条件调用 NextID 并覆盖 incoming.ID，后续引用仍使用导入记录中的原 ID。现有 TestImportCLICreatesNewIDs 只覆盖省略 ID 和 ID=0。

## 修复计划与验收

1. 只有缺省和 ID=0 才调用 NextID；未占用的正整数原样保留。复用 EnsureIDFree 检查损坏文件保留的 ID；沿用旧记录、同日和同号冲突规则。
2. 测试非连续 ID、导入相互引用的记录后的 ID 指向（两种记录顺序）、损坏文件保留的 ID、自动分配和已有 ID 更新；成功后 issues check 通过。

修复后运行适用的定向 Go 测试、`go test ./...` 和 `issues check`。
