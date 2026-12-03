---
id: 64
title: 'Roadmap: beads feature analysis rollout'
status: closed
priority: medium
labels:
    - roadmap
    - from-beads
relations:
    related-to:
        - 61
        - 62
        - 63
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 背景
对比 /home/msc802/code/go/beads 的功能集之后，按收益/成本比把可引入项分成三批，已拆成独立步骤 issue（#45–#60）。

## 三批
- 第一批（#61）：#45 #46 #47 #48 #49 #50 #51 —— 高收益、低成本，修正真实缺陷并补齐日常命令。
- 第二批（#62）：#52 #53 #54 #55 #56 #57 —— 发现与编排能力。
- 第三批（#63）：#58 #59 #60 —— 需先做设计决策。

## 明确不引入（记录以免重复讨论）
- formulas / molecules / protos / wisps / gates
- serve / sync / federation / Dolt 系（diff、history --events、conflicts、compact、flatten、gc、recompute-blocked）
- events journal / audit / provenance
- 自定义 status 分类与 issue types、routing / multi-repo / merge-slot / swarm / reclaim
- memory 系统、query DSL、--metadata 任意 JSON、human 队列命令（改用 label human）

## 判定原则
1. 必须是 git 原生、无守护进程、无数据库。
2. 不引入 AI 或网络依赖。
3. 新行为走新旗标，默认输出保持兼容。
4. 复杂度必须换来可验证的能力，不能只为了对齐 beads。

## Note 2026-12-03

Closed: all three batches are closed and the roadmap has nothing left to schedule. Batch 1 (#61): #45 orphans, #46 note, #47 cycle rejection, #48 stats, #49 list filters plus new --body-file/--silent, #50 history and #51 version. Batch 2 (#62): #54 suggest/claim next, #53 stale, #57 prime, #55 find-duplicates, #56 graph layers/DOT and #52 export/import. Batch 3 (#63): #58 parent/children decided against, #59 defer-until landed, #60 ID collisions resolved as plain integers plus new --id and check as the merge gate. Each step landed as its own commit with a ## Note recorded before issues done. The deliberately excluded set is unchanged and still recorded here: formulas/molecules/protos/wisps/gates, serve/sync/federation/Dolt, the events journal and provenance, custom status classes and issue types, routing/multi-repo/merge-slot/swarm/reclaim, the memory system, the query DSL, --metadata arbitrary JSON and the human queue commands. The four judgement principles held: git-native with no daemon and no database, no AI and no network dependency, new behaviour behind new flags with default output unchanged, and complexity only where it buys a verifiable capability. Docs now cover every runnable command: README and .issues/.agent.md gained export/import, SKILL.md gained note, board and the rest, and all three state the defer and ID decisions. Verified: go run ./cmd/issues --help minus issues/completion/help has no missing entry in any of the three docs; make fmt-check, make lint (go vet + golangci-lint, 0 issues), go test ./... and issues check (No problems found, database consistent) all pass. No tag and no publish: the release process stays with #35.
