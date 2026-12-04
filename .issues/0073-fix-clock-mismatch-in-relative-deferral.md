---
id: 73
title: Fix clock mismatch in relative deferral CLI tests
status: closed
priority: high
labels:
    - bug
    - test
relations:
    related-to:
        - 59
created: "2026-12-04"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 问题

`go test ./...` 在 `TestDeferCmdRelativeDates/tomorrow` 和 `TestDeferCmdRelativeDates/plus_days` 失败。测试把 `defer` 的写入时钟固定在 2026-12-03，两个用例写入 2026-12-04；随后的 `next` 读取使用系统时间，到了该日期就按正常规则显示事项，与测试预期冲突。

## 验收

- 让测试的写入和到期判断使用一致的固定时刻，不依赖运行日期。
- 保留到期当日可见的行为。
- 定向测试与 `go test ./...` 通过。
