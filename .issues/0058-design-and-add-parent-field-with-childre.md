---
id: 58
title: Design and add parent field with children listing and epic closure hints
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
beads 的层级 ID（bd-a3f8.1）、parent-child 依赖、bd children、bd epic status / epic close-eligible。

## 需要先决策
本项目刻意只有 4 种关系（blocks/depends-on/related-to/duplicates），无 parent。引入层级会扩大 schema。三个候选方案：
- A：新增 parent: int 字段（单父），children 由扫描得出；不参与 blocks 图。
- B：用现有 depends-on 表达父子（零 schema 变更，但关闭语义会混入阻塞语义）。
- C：不引入，用 label parent:<id> 表达。

## 倾向
方案 A。理由：children 是天然的树查询，depends-on 是图；混用会让 next 的候选判定误把「子未完成」当成「被阻塞」。但必须先确认是否真的需要拆分大 issue。

## 实现步骤（若采纳 A）
1. internal/issue/issue.go 增加 Parent int `yaml:"parent,omitempty"`。
2. Validate：parent 必须存在、不得自指、不得成环（复用 b1_cycle 的检测）。
3. 新增 issues children <id>：列出直接子项，默认含全部状态（与 beads 一致）。
4. 新增 issues new --parent <id>；issues set <id> parent <id|0>。
5. close 时若存在未关闭子项，按现有 openBlockers 的非交互式规则提示并拒绝，除非 --force（复用 cmd/close.go:117 的模式）。
6. 新增 issues epic status [--eligible-only]：列出有子项的 issue 及其完成比例；--eligible-only 只显示全部子项已关闭的。
7. 更新 .issues/.agent.md 的 schema 段。

## 涉及文件
- internal/issue/issue.go、store.go、relations.go（如校验复用）
- cmd/children.go、cmd/epic.go（新增）
- cmd/new.go、cmd/set.go、cmd/close.go
- 文档与测试

## 验收标准
- [ ] 父子关系可创建、可列出、可解除（parent 设 0）。
- [ ] 父不存在时创建报错。
- [ ] 父链成环时报错。
- [ ] 有未关闭子项时 close 在非 TTY 下拒绝，--force 可覆盖。
- [ ] 现有 44 个 issue 文件无需迁移即可读取（omitempty）。

## 风险
破坏「4 种关系」的简洁契约；需要在 README 明确 parent 不是关系，而是结构字段。建议先与维护者确认。
