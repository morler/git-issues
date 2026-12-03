---
id: 60
title: Decide how to avoid ID collisions across parallel branches and worktrees
status: closed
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
        - 66
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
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

## Note 2026-12-03

Closed: decision is option A. IDs stay plain integers (0001, 0002, …): sortability and readability beat hash IDs, and an unreadable ID is worse than a merge conflict. Why not B/C: both break the numeric ID contract. relations is []int, the filename prefix is the fallback source of truth, and a hash would force []string plus a full migration of all 64 issue files and every relation; the issue forbids adding complexity to match beads. Why not D: D keeps only the existing checkDuplicateIDs, which reports after the merge but still leaves two files fighting over one number with no supported way out. A is the smallest change that makes the collision loud at creation time and still keeps check as the merge gate. No automatic rebase: renumbering is a human call. Implemented: `issues new --id N`; 0 and negative are rejected as invalid --id before any write; an occupied ID is refused with `refusing to create #N: ID already in use`, including an ID that exists only as a corrupted file, because the filename keeps reserving it; a free ID past the max is accepted and the next default allocation continues from the new max. issue.EnsureIDFree is read-only and exported, so the guard is testable and cannot drift from the sequential scan it sits beside. check keeps duplicate-ID detection unchanged: it reports each duplicate once and names every file, and --fix still does not resolve duplicates, because deleting or renumbering one side (and every relation pointing at it) is a human decision. Docs: README worktree section, .issues/.agent.md and the skill Quick Reference now state the decision, that IDs are integers and never reused, that check is the merge gate, and the habit: run issues check immediately after merging, before the next issues new. Verified in a temp repo: new --title One gave #1; new --title Seven --id 7 gave #7; the next default new gave #8; a second --id 7 failed with the conflict message and exit 1 and wrote no file; --id 0 and --id -1 failed as invalid; --id 20 was accepted and the next default gave #21; check stayed `No problems found. Database is consistent.`; list showed 1 7 8 20 21. A hand-merged two-branch fixture that both wrote 0002 was still detected: `✗ Duplicate ID #2 in files: 0002-from-a.md, 0002-from-b.md`, and --fix left it reported with exit 1, which is the documented human-decision boundary. go test ./... passes (new table test for EnsureIDFree covering free, occupied, corrupted, empty and missing-dir cases), make fmt-check and make lint (go vet + golangci-lint, 0 issues) pass. No tag, no publish, no auto-rebase.
