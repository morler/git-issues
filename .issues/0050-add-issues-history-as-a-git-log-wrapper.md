---
id: 50
title: Add issues history as a git log wrapper for one issue
status: open
priority: high
labels:
    - enhancement
    - from-beads
    - batch-1
    - cli
relations:
    related-to:
        - 61
created: "2026-12-03"
updated: "2026-12-03"
---

## 来源
beads 的 bd history（Dolt 提交历史）、bd diff（两个提交间的 issue 差异）。本项目不需要 diff：git 原生提供。

## 背景
issue 是 Markdown 文件，文件名在创建后不变（internal/issue/slug.go），因此 git log --follow 可以直接给出该 issue 的完整变更史。目前用户必须自己拼路径。

## 实现步骤
1. 新建 cmd/history.go：issues history <id>。
2. 用 issue.LoadByID 得到 FilePath，转换为相对仓库根目录的路径（用 filepath.Rel 与 git rev-parse --show-toplevel 的结果）。
3. 执行 git log --follow --format=%h%x09%ad%x09%s --date=short -- <path>。
4. 默认输出一行一提交；--patch 追加 -p；--limit N 追加 -n N（0 表示不限）。
5. 无提交时输出 "No history for #ID (file is not committed yet)."；文件已被删除时 git log 仍可工作，用 --follow 处理重命名。
6. 不在 git 仓库内或文件路径解析失败时给出清晰错误。
7. 增加 --format json，输出 [{sha,date,subject}]，便于脚本消费。

## 涉及文件
- cmd/history.go（新增）
- cmd/history_cli_test.go（新增）
- README.md、.issues/.agent.md

## 验收标准
- [ ] 修改并提交某个 issue 后，issues history <id> 列出全部相关提交，且不包含其他文件的提交。
- [ ] --patch 显示 diff。
- [ ] --limit 1 只显示最新一条。
- [ ] 新创建未提交的 issue 输出未提交提示而不是报错。

## 测试
- 临时 git 仓库中创建 .issues、提交两次修改，断言输出行数与 --limit 行为。

## 注意
不要实现 issues diff：git diff 已足够，包装它只会增加维护面。
