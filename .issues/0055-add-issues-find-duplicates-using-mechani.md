---
id: 55
title: Add issues find-duplicates using mechanical title similarity
status: closed
priority: medium
labels:
    - enhancement
    - from-beads
    - batch-2
    - cli
relations:
    related-to:
        - 62
created: "2026-12-03"
updated: "2026-12-03"
closed: "2026-12-03"
---

## 来源
beads 的 bd find-duplicates --method mechanical（分词 + Jaccard 相似度，阈值默认 0.5，无需 API key）与 bd duplicates（内容哈希完全相同的分组）。

## 背景
本项目有 duplicates 关系（internal/issue/relations.go 的 RelationDuplicates），但只能手工建立；44 条规模下 O(n²) 对比完全可接受。

## 实现步骤
1. 新建 cmd/duplicates.go，命令名 issues find-duplicates（避免与关系名 duplicates 混淆）。
2. 文本预处理：小写、按非字母数字切分、丢弃长度 < 3 的词、去停用词（简短静态表）；英文为主，中文按整段保留（unicode.IsLetter 判定即可）。
3. 只比较标题（本项目 body 是自由 Markdown，噪声大）；可选 --include-body 后续再加，不在本次范围。
4. 计算每对的 Jaccard = |交集| / |并集|，阈值 --threshold 默认 0.5。
5. 默认只比较非关闭 issue（closed 与 wontfix 排除），--status all 可包含。
6. 输出按相似度降序，最多 --limit 20 对：0.72  #12 title a  ~  #34 title b。
7. --format json 输出 [{a,b,score}]。
8. 只报告，不自动合并；--relate 可选地在确认后写 duplicates 关系（默认关闭）。
9. 不引入任何 AI / 网络调用。

## 涉及文件
- cmd/duplicates.go（新增）
- cmd/duplicates_cli_test.go（新增）
- README.md、.issues/.agent.md

## 验收标准
- [ ] 两个几乎相同的标题能被找出，分数合理。
- [ ] 完全无关的标题不出现。
- [ ] 关闭的 issue 默认不参与。
- [ ] --threshold 1.0 时只输出完全相同的词组。
- [ ] 空 .issues 不 panic。

## 测试
- 表驱动：完全重复、词序不同、共享一个词、无交集。

## 注意
不做语义相似、不调用 LLM；需要时人工看。

## Note 2026-12-03

Closed: `issues find-duplicates [--threshold T] [--status S] [--limit N] [--relate] [--format text|json]` finds issues whose titles look alike. Titles are lowercased, split on non-letter non-digit runes, and stop words plus short Latin words are dropped. CJK runs are kept whole: a CJK run is a word, and splitting by rune would make unrelated titles collide, so "修复" survives despite being two runes. The length filter is therefore ASCII-only (isASCIIToken), and fix/add are kept because they carry meaning rather than being glue. Only titles are compared: bodies are free-form Markdown whose link and command noise swamps the word overlap. Score is Jaccard = |intersection| / |union|; an empty token set on either side scores 0, not 1, because two titles with no usable words are noise and must not look like a perfect match. Pairs are compared once with a < b, ordered by score desc then IDs, and --threshold (default 0.5, must be 0..1) with --limit (default 20, 0 for all). The default set is open and in-progress; --status overrides it, including all. Text output is `0.72  #12 title a  ~  #34 title b`, one pair per line; --format json is [{a,b,score}] and [] when empty. No matches prints "No duplicate issues found (threshold 0.50)." --relate writes a duplicates relation for every reported pair through issue.AddRelation, so both sides stay consistent and a pair that is already related is a no-op; without it the command only reports. A pair whose target disappeared between scan and write is skipped, because check reports it. No merging, no closing, no auto-commit; no semantic similarity, no LLM, no network calls. This is a heuristic: shared words are not the same issue, and a human must look before relating. O(n^2) is fine at this project file scale. Unit tests cover DuplicateTokens on plain, short-word, stop-word, digit, punctuation, CJK and empty titles, Jaccard on identical, disjoint, one-shared, subset and empty sets, and FindDuplicatePairs ranking, threshold 1.0, ordering and no-overlap silence; CLI tests cover the text table, JSON with jq, --threshold 1.0, --limit, --status all, an empty repo, --relate writing both sides and staging it, no writes without --relate, and bad --threshold/--limit/--status/--format plus a positional argument. Verified in a temp repo with 1 Fix login bug, 2 Fix the login bug, 3 Add dark mode, 4 Bug in login flow and 5 a closed Fix login bug: default finding reported #1 ~ #2 at 1.00 and #1/#2 ~ #4 at 0.50, omitted #3 and closed #5; --threshold 1.0 left only #1 ~ #2; --status all added #5; --limit 1 kept the top pair; --relate wrote #1 duplicates #2 and #2 duplicates #1 and staged both with auto_stage on; check stayed clean; the real repo found none. go test ./..., make fmt-check and make lint (go vet + golangci-lint, 0 issues) pass. README, .issues/.agent.md and the skill Quick Reference are updated.
