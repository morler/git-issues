---
id: 56
title: Add layered graph output and DOT export
status: open
priority: medium
labels:
    - enhancement
    - from-beads
    - batch-2
    - cli
relations:
    depends-on:
        - 47
    related-to:
        - 62
created: "2026-12-03"
updated: "2026-12-03"
---

## 来源
beads 的 bd graph --dot（交给 graphviz）与分层输出（Layer 0 = 可立即开始，同层可并行），以及 --open。

## 背景
cmd/graph.go 目前只有 ASCII 树（--open-only、--root），环只在渲染时警告（cmd/graph.go:104）。分层视图对并行/多 agent 排期最有用。

## 实现步骤
1. 在 cmd/graph.go 增加 --layers：
   - 基于 blocks 与 depends-on 合并成先后序图，做拓扑分层（Kahn 算法）：无未完成前驱的为 Layer 0。
   - 输出每组 "Layer N" 加该层 issue 列表；层内按优先级降序、ID 升序。
   - 图中有环时，剩余节点单独输出为 "Cycle: #a #b ..." 并不崩溃（依赖 b1_cycle 的检测函数）。
2. 增加 --dot：输出 digraph issues { ... }，节点 label 含 ID/标题/状态/优先级，边为 blocks 与 depends-on（不同颜色或样式）。文件头部注释说明用法：issues graph --dot | dot -Tsvg > graph.svg。
   - 注意转义标题中的引号与反斜杠。
3. --layers 与 --dot 互斥；与 --root 组合时只处理该子图。
4. 保持现有默认输出完全不变（现有 graph_test.go / graph_cli_test.go 必须继续通过）。

## 涉及文件
- cmd/graph.go
- cmd/graph_test.go、cmd/graph_cli_test.go
- README.md、.issues/.agent.md

## 验收标准
- [ ] 链 1→2→3 输出 Layer 0: #1、Layer 1: #2、Layer 2: #3。
- [ ] 菱形中两条路径的终点落在同一层。
- [ ] --dot 输出可被 dot -Tsvg 处理（有 graphviz 时手工验证）。
- [ ] 含环时 --layers 输出 Cycle 段而不是死循环。
- [ ] 默认 graph 输出与改动前逐字节一致。

## 测试
- 用固定 fixture 断言分层结果；DOT 只断言关键片段（节点与边），不做全量 golden。

## 注意
--html 与交互视图不做：本项目没有前端依赖，且 dot 已覆盖可视化需求。
