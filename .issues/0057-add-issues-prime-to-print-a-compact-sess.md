---
id: 57
title: Add issues prime to print a compact session-start context
status: open
priority: medium
labels:
    - enhancement
    - from-beads
    - batch-2
    - cli
relations:
    depends-on:
        - 48
    related-to:
        - 62
created: "2026-12-03"
updated: "2026-12-03"
---

## 来源
beads 的 bd prime（每次动态输出当前工作流上下文，支持裁剪）与 bd onboard（把 minimal snippet 写进 agent 指令文件）。

## 背景
cmd/init.go:134 把 agentMD 一次性写入 .issues/.agent.md，之后永不更新，内容会随命令演进过期（例如 README 已提到的新命令）。AGENTS.md 要求会话开始先读 .agent.md、再跑 issues next 与 issues blocked，这是两次调用。

## 实现步骤
1. 新建 cmd/prime.go：issues prime，固定输出（目标 40 行以内）：
   - 一行 schema 摘要（状态与优先级取值）；
   - Next：复用 next 的候选判定，输出 1 条；
   - Ready 数量、Blocked 数量（各一行）；
   - 按状态的计数摘要（复用 b1_stats 的计算，若尚未实现则内联同样的逻辑）；
   - 「工作流三步」提醒（next → claim → done）；
   - 结尾一行：完整上下文见 .issues/.agent.md。
2. 增加 --format json，输出 {next, ready_count, blocked_count, by_status}。
3. 增加 --max-lines N（默认 40）用于手动裁剪；超出时截断并提示。
4. 不读取 .issues/.agent.md 的内容，不做记忆系统。
5. 不在输出里嵌入整份文档。

## 涉及文件
- cmd/prime.go（新增）
- cmd/prime_cli_test.go（新增）
- README.md
- .issues/.agent.md、skills/git-issues/SKILL.md（加一句建议在 SessionStart 跑 issues prime）

## 验收标准
- [ ] 在任意 .issues 仓库运行输出稳定、无随机顺序。
- [ ] 空 .issues 时 Next 段显示没有可执行项而不是报错。
- [ ] --format json 可被 jq 解析。
- [ ] 输出行数不超过 --max-lines（含截断提示）。

## 测试
- 固定 fixture 断言关键行；JSON 断言字段存在。

## 注意
不要做成「自动注入 hook」；本项目不含安装 hook 的能力，这属于使用者自己的配置。
