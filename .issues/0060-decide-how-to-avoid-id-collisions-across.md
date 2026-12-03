---
id: 60
title: Decide how to avoid ID collisions across parallel branches and worktrees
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
        - 52
created: "2026-12-03"
updated: "2026-12-03"
---

## 来源
beads 的 hash ID（bd-a1b2，4/5/6 位自适应，25% 生日碰撞阈值）与 bd create --graph / --id 显式 ID；以及本轮分析中识别出的本项目最大结构性风险。

## 背景
internal/issue/id.go:23 NextID 扫描 .issues/ 文件名取最大 ID + 1；两个分支各自 new 会得到同一个号，合并时冲突。README 与 .agent.md 只能用「只在 main 上 new」规避。beads 的 hash ID 从根上消除冲突，代价是不可读、不可排序、与现有 0001-slug.md 命名不兼容。

## 候选方案
- A：保持自增，加 new --id N 显式指定 + 写入前检测冲突 + 冲突时提示 rebase（最小改动）。
- B：ID 加分支/机器前缀（如 0007a），破坏数字类型与全库引用（relations 是 []int）。
- C：改用 hash ID，全量迁移，代价最大，关系字段要变 []string。
- D：不加机制，只在 check 中检测重复 ID（已有 checkDuplicateIDs）并在 new 时提示「请确认在 main」。

## 实现步骤
1. 先写一份 design note，列出 A–D 的成本/收益与本项目定位（git-native、无锁、低技术债）。
2. 若选 A：new --id N 在 N 已存在时报错；不加自动 rebase。
3. 无论选哪个，都在 check 中保留重复 ID 检测（已有，见 cmd/check.go:138），并补一条文档：合并后立即运行 issues check。
4. 若选 C 之外，明确记录「ID 是数字、不可排序性不是问题、可读性优先」的决策。

## 涉及文件
- 文档为主：README.md、.issues/.agent.md、CLAUDE.md
- 若落地 A：cmd/new.go、internal/issue/id.go

## 验收标准
- [ ] 形成书面决策并记录在本 issue 的正文（结论段）。
- [ ] 若落地代码，new --id 的行为有测试覆盖。
- [ ] README 的 worktree 章节与新决策一致。

## 注意
这是设计任务，允许结论是「保持现状 + 强化文档」。不要为了对齐 beads 而引入复杂度。
