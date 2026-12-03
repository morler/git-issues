---
id: 49
title: Extend list filters and add body-file and silent flags to new
status: closed
priority: high
labels:
    - enhancement
    - from-beads
    - batch-1
    - cli
relations:
    related-to:
        - 61
        - 68
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 来源
beads 的 list/ready 过滤旗标与 create 的 --body-file/--silent。

## 背景
cmd/list.go:17-24 现有过滤：--status、--priority、--label（OR）、--blocks、--depends-on、--sort、--format。缺上限、缺 AND 标签、缺 glob、缺标题搜索。cmd/new.go 缺 stdout 输入与静默输出。

## 实现步骤
1. cmd/list.go 新增：
   - --limit int，默认 0 表示不限；在 sortIssues 之后截断（先排序再截断，保证结果确定）。
   - --label-all stringSlice，AND 语义，与现有 --label 的 OR 语义并存；两者都给定则同时满足。
   - --label-pattern string，用 path.Match 做 glob（如 tech-*），与 --label/--label-all 组合为 AND。
   - --title-contains string，大小写不敏感的 strings.Contains。
2. cmd/new.go 新增：
   - --body-file <path>，- 表示 stdin；与 --body 同时给出时报错，避免静默覆盖。
   - --silent，只输出 ID 加换行，供脚本使用；现有输出 Created: .issues/xxx.md (#N) 保持不变。
3. 更新 validateListFlags（cmd/list.go:94）覆盖新增参数的非法值；空的 --label-pattern 视为未设置。
4. 更新 emptyListMessage，让新增过滤条件也出现在「没有匹配」提示里。
5. 同步更新 command reference 相关文档：README.md、.issues/.agent.md，以及 skills/git-issues/SKILL.md 的 Quick Reference（如适用）。
6. 明确不改现有 --label 的 OR 语义（README 已文档化），只在帮助文本里说明 OR 与 --label-all 的差别。

## 涉及文件
- cmd/list.go、cmd/list_cli_test.go
- cmd/new.go、cmd/new_cli_test.go
- README.md、.issues/.agent.md、skills/git-issues/SKILL.md

## 验收标准
- [ ] issues list --limit 2 只输出 2 行，且是排序后的前 2 行。
- [ ] --label bug --label auth 仍为 OR；--label-all 要求同时具备。
- [ ] --label-pattern 'tech-*' 匹配 tech-debt，不匹配 debt。
- [ ] --title-contains 大小写不敏感。
- [ ] issues new --body-file - 从管道读正文；与 --body 同用时报错。
- [ ] issues new --silent 输出纯数字，可直接 ID=$(issues new --silent ...)。
- [ ] 非法 --limit（负数）报错。

## 测试
- list_cli_test.go 覆盖各过滤组合与 limit 截断顺序；new_cli_test.go 覆盖 stdin 与 silent。

## 注意
不要加 --offset/--pager：文件规模用不上，且 COBRA 分页会破坏管道。

## Note 2026-12-03

Closed: `issues list` gains four filters and a cap, and `issues new` gains stdin/file input and silent output. list: `--limit N` truncates after sortIssues so the cut is deterministic rather than directory-ordered (0 means no limit); `--label-all` is AND and coexists with the existing OR `--label`, so both given must all hold; `--label-pattern` is a path.Match glob such as tech-*; `--title-contains` is a case-insensitive substring search. validateListFlags rejects negative --limit and an invalid glob (path.Match is probe-called on an empty string) before any load, and emptyListMessage now names the new filters so an empty table is not mistaken for an empty database. The OR semantics of --label are unchanged. There is deliberately no --offset or pager: the file scale does not need them and paging would break pipelines. new: `--body-file <path>` reads the body from a file, `-` reads stdin (same helper as `issues note`), `--silent` prints only the ID plus a newline so ID=$(issues new --silent ...) works. --body with --body-file is refused as mutually exclusive before anything is written, rather than letting one silently win. Docs synced in README.md, .issues/.agent.md and skills/git-issues/SKILL.md. Verified in a temp repo with five issues: --limit 2 yields 1 4 (sorted first two), --label bug --label auth is OR (1 4), --label-all bug --label-all auth is AND (1), --label-pattern tech-* matches 3 only, --title-contains AUTH matches 4 case-insensitively, negative --limit and a bad glob error, --body-file writes the file body, --body with --body-file errors with no file created, piped --body-file - and --silent both work. fmt-check, lint (go vet + golangci-lint, 0 issues) and go test ./... pass.
