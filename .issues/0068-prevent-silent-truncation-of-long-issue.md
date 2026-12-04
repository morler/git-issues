---
id: 68
title: Prevent silent truncation of long issue body lines
status: closed
priority: high
labels:
    - bug
relations:
    related-to:
        - 46
        - 49
        - 52
created: "2026-12-03"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 核实结果

临时库用 new --body-file - 写入单行 70,000 字符的正文：Markdown 文件 70,113 字节，export 只有 143 字节。internal/issue/issue.go:70–117 以默认 bufio.Scanner 读取整文件，正文循环未处理 Scanner.Err；导入则明确接受超过 64 KiB 的 JSONL 记录。失败读取后执行修改命令可能把截断内容写回。

## 修复计划与验收

1. 将前置 YAML 边界识别与正文读取分开，避免正文隐含 64 KiB 单行上限；若仍设显式限制，超过时返回可识别错误，绝不返回部分成功。保留前置分隔符、空行与换行兼容性。
2. 增加 Parse/Marshal 测试，以及 >64 KiB 正文的 CLI 导入、导出、追加 note 回归；比较正文和后续行均未丢失。

修复后运行适用的定向 Go 测试、`go test ./...` 和 `issues check`。
