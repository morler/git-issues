---
id: 64
title: 'Roadmap: beads feature analysis rollout'
status: open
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
