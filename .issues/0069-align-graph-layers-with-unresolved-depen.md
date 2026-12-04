---
id: 69
title: Align graph layers with unresolved dependency semantics
status: closed
priority: medium
labels:
    - bug
    - cli
relations:
    related-to:
        - 21
        - 47
        - 56
created: "2026-12-03"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 核实结果

临时库中 #1 blocks #2，关闭 #1 后 issues next 返回 #2，但 graph --layers 仍将已关闭 #1 单独放在 Layer 0、#2 放在 Layer 1。静态复核：cmd/graph.go:165–222、312–324 只读 Blocks；仅有 DependsOn 的边在分层、DOT、根子图中遗漏，与 #56 的计划不符。

## 修复计划与验收

1. 对 layers/DOT 建立共享的可见有向边，复用 internal/issue/graph.go 的先后关系定义，将 blocks 与反向 depends-on 去重。保留 --root 的后继子图、--open-only、稳定排序及默认树输出。
2. 让已结束的前置项不延迟未完成任务的工作层；已结束节点如何展示与层次分离，在帮助中明确。
3. 增加关闭或 wontfix 的前置项、单侧和双侧关系、根子图与循环的 CLI 用例；检查 #2 与 next 的结果一致，DOT 每条边仅一次，默认树回归通过。

修复后运行适用的定向 Go 测试、`go test ./...` 和 `issues check`。
