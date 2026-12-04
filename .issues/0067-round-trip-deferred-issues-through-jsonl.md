---
id: 67
title: Round-trip deferred issues through JSONL export and import
status: closed
priority: high
labels:
    - bug
    - cli
relations:
    related-to:
        - 52
        - 59
created: "2026-12-03"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 核实结果

临时库唯一 issue 设为永久延期后，默认 issues export 输出 0 行。cmd/export.go:64–77 复用了 list 默认隐藏延期的过滤器；exportRecord 和 cmd/import.go:140–151 也没有延期字段，较新记录重建 issue 时会清掉延期设置。

## 修复计划与验收

1. 明确 export 默认包含延期项，仍遵循显式过滤条件；在 JSONL 记录和内容比较中加入 deferred 与 defer-until。
2. 定义旧 JSONL 缺字段与显式清除的语义：旧格式更新不误清本地状态，新格式可明确清除。同步帮助和 README，不改变 list/next 的默认筛选。
3. 测试永久、未来日期、已到期、清除、旧记录兼容，以及存在同日冲突时仍保留本地。

修复后运行适用的定向 Go 测试、`go test ./...` 和 `issues check`。
