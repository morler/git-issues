---
id: 47
title: Reject relation cycles in relate and report them in check
status: closed
priority: high
labels:
    - bug
    - from-beads
    - batch-1
relations:
    blocks:
        - 56
    related-to:
        - 61
        - 65
        - 69
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 来源
beads 的 bd dep add 逐边做环检测（--no-cycle-check 可跳过），bd doctor 把 circular dependencies 列为检查项。本项目目前两处都缺。

## 背景（真实缺陷）
- cmd/check.go 的检查项只有 broken files、duplicate IDs、Validate、duplicate labels、orphans、symmetry、status（runCheck 在 cmd/check.go:91），没有环检测。
- 唯一的环提示在渲染时：cmd/graph.go:104 打印 Warning: cycle detected at #N, truncating。
- internal/issue/relations.go:27 AddRelation 写入前不做任何图校验，因此 relate 1 blocks 2 之后再 relate 2 blocks 1 会成功写盘。
- 后果：环上所有 issue 的 depends-on 都有未关闭依赖，issues next 永远选不出它们，issues blocked 会一直列出它们。

## 实现步骤
1. 在 internal/issue/relations.go 增加图工具（或新建 internal/issue/graph.go）：
   - buildEdges(issues []*Issue) map[int][]int，方向统一为「依赖 → 被依赖」之外的判定用边：blocks 的 A→B 视为 A 必须先于 B；depends-on 的 A→B 视为 B 必须先于 A（即与 blocks 反向合并成同一张先后序图）。
   - FindCycle(issues, extraEdge) 返回环上节点序列；用三色 DFS（白/灰/黑）而不是递归 visited 布尔，避免把菱形误判为环（cmd/graph.go 的 path/printed 双 map 就是同类问题的既有教训，见 #21）。
2. AddRelation 中，仅当 relation 是 blocks 或 depends-on 时先做 WouldCreateCycle 检查；related-to 与 duplicates 不参与。
3. 成环时返回错误，消息包含完整环路径：refusing to add relation: cycle #1 -> #2 -> #1。
4. cmd/relate.go 直接透传该错误（当前已经 return err）。
5. cmd/check.go 新增 checkCycles：
   - 构建全图，找出所有环，每个环只报告一次（把环上最小 ID 作为 key 去重）。
   - 作为 error 报告（退出码 1），不做 --fix 自动修复：删哪条边是人的决策。
6. 保持 runCheck 的结构：新增方法挂在 checkContext 上，在 runCheck 里按现有顺序调用。
7. 更新 printCheckReport 的说明文字（如有）。

## 涉及文件
- internal/issue/relations.go
- internal/issue/graph.go（可选新增）
- cmd/check.go
- cmd/relate.go
- 对应 *_test.go

## 验收标准
- [ ] issues relate 1 blocks 2 后 issues relate 2 blocks 1 失败，退出码非 0，错误包含环路径。
- [ ] 手工编辑文件制造环后 issues check 退出码 1 并列出该环一次。
- [ ] 菱形 DAG（1 blocks 2、1 blocks 3、2 blocks 4、3 blocks 4）不报环。
- [ ] related-to 互指不报错。
- [ ] 自引用仍由现有 sourceID == targetID 分支拦截。

## 测试
- internal/issue 表驱动测试：链、环、菱形、自环、多环。
- cmd/check_test.go 增加坏数据的 fixture。

## 注意
图规模是文件数，O(V+E) 足够；不要引入图算法依赖。
