---
id: 46
title: Add issues note to append to an issue body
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
beads 的 bd note（追加到 notes）与 bd comment（独立评论流）。本项目一个 issue 一个 Markdown 文件，评论流会破坏单文件模型，因此只取「追加」这一半，合并成一个 note 命令。

## 背景
当前只能通过 issues edit（cmd/edit.go）在 $EDITOR 里改正文，或用 close --reason 追加 ## Closed（cmd/close.go:74）。agent 在长任务中记录进展没有低成本入口。

## 实现步骤
1. 新建 cmd/note.go：issues note <id> [text...]。
2. 支持三种输入，互斥：
   - 位置参数拼接（空格连接）；
   - --stdin 从标准输入读；
   - --file <path> 从文件读，- 表示 stdin。
3. 追加格式固定为：先确保正文末尾恰好两个换行，再写 "## Note YYYY-MM-DD" 加空行加内容加一个结尾换行。日期用 issue.Today()。
4. 空内容（trim 后为空）报错，不写盘。
5. 复用 config.Load + issue.LoadByID + issue.Save，成功后按 cfg.AutoStage 调用 git.Stage。
6. 输出 Appended note to #ID。
7. 不新增子命令，不做删除/编辑 note。

## 涉及文件
- cmd/note.go（新增）
- cmd/note_cli_test.go（新增）
- README.md、.issues/.agent.md

## 验收标准
- [ ] issues note 5 "waiting on CI" 后 issues show 5 能看到新段落。
- [ ] 追加两次产生两个带日期的段落，不覆盖旧内容。
- [ ] 正文原本没有结尾换行时不会产生多余空行。
- [ ] --stdin 与 --file - 行为一致。
- [ ] 不存在的 ID 返回错误且不创建文件。

## 测试
- 表驱动测试覆盖：位置参数、stdin、file、空输入、无结尾换行的既有正文。

## 注意
close --reason 已经写 ## Closed；note 与其保持同样的标题层级与空行风格，避免正文格式分裂。

## Note 2026-12-03

Closed: `issues note <id> [text...]` appends a dated note to the body. Input is exactly one of positional words, `--stdin`, or `--file <path>` (`-` reads stdin); mixing text with `--stdin`/`--file` is refused, as are blank content and an unknown ID, and none of those cases touch the file. Notes stay in ascending date order: Save stamps updated with today, so a note written days after an earlier one would otherwise read out of order; same-day notes append after the last note of that date, an older date is inserted before newer sections, and a human-written `## Notes` heading is left alone. Exactly one blank line separates sections and the body ends with a single newline, matching the `## Closed` layout from `close --reason`. Verified: positional and piped input produce identical sections, two notes yield two dated headings, a body without a trailing newline gains no extra blank line, and `check` stays clean. README and `.issues/.agent.md` document the new command.
