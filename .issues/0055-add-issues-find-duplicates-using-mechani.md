---
id: 55
title: Add issues find-duplicates using mechanical title similarity
status: open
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
