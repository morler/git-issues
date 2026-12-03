---
id: 52
title: Add issues export and import as JSONL with upsert by updated date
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
        - 60
created: "2026-12-03"
updated: "2026-12-03"
---

## 来源
beads 的 bd export / bd import（JSONL 增量 upsert：updated_at 严格更新才覆盖，同秒冲突本地胜，reported as stale_skipped_ids / tie_kept_local_ids）。

## 背景
internal/issue/issue.go:52 的 Body 字段是 yaml:"-" json:"-"，所以现有 list --format json 与 show --format json 都不含正文。当前 JSON 输出无法用于备份或与其他工具互通；README 的 GitHub 导入靠一段 jq 循环。

## 实现步骤
1. 新建 cmd/export.go：issues export [--output FILE]，默认写 stdout。
   - 输出每行一个 JSON 对象，字段：id、title、status、priority、labels、relations、created、updated、closed、body。
   - 不要复用 Issue 结构体的 json tag（body 被忽略）；定义独立的导出结构体 exportRecord，避免影响现有 JSON 输出契约。
   - --status all|open|... 复用现有过滤语义。
2. 新建 cmd/import.go：issues import [--file PATH]，- 表示 stdin，默认 .issues/import.jsonl（不要静默读 stdin）。
   - 行格式为 exportRecord；只有 title 必填。
   - upsert 规则：同 ID 且导入的 updated 严格大于本地 updated 才覆盖；相等时本地胜并计入 tie_kept_local_ids；更旧计入 stale_skipped_ids。
   - 新 ID 直接创建，但若 ID 已被占用且内容不同，输出冲突并跳过（不要静默覆盖）。
   - 单行解析失败时报告行号并跳过，最终退出码非 0；成功条数在末尾汇总。
3. 关系写入走 issue.AddRelation，保持双向一致；导入后提示运行 issues check --fix。
4. 明确文档：这不是备份方案，git 才是；export 用于互通与迁移。
5. 不做 --scrub/--include-memories 等 beads 专属旗标。

## 涉及文件
- cmd/export.go、cmd/import.go（新增）
- cmd/export_cli_test.go、cmd/import_cli_test.go（新增）
- README.md、.issues/.agent.md

## 验收标准
- [ ] export 输出可被 jq -c 逐行解析，且包含 body。
- [ ] export | import 往返后文件内容无差异（日期精度到天，需注意同一天往返不覆盖）。
- [ ] 更旧的记录被跳过并计数。
- [ ] 相同 updated 时本地内容不变。
- [ ] 格式错误的行报告行号，其余行仍被处理。
- [ ] 导入后的关系双向一致。

## 测试
- 临时目录构造 issue 文件，跑 export→import 往返，比较文件哈希；再构造冲突场景断言 skip/tie 计数。

## 风险
- 日期只有 YYYY-MM-DD 精度（internal/issue/issue.go:173 Today()），同一天内的多次修改无法用 updated 判断先后。文档必须写明：同日冲突一律本地胜，因此跨机器同步仍需人工检查。
- 该精度问题也是 b3_ids 讨论 ID/并发冲突的一部分。
