---
id: 70
title: Keep deferred issues out of post-close suggestions and claims
status: closed
priority: medium
labels:
    - bug
    - cli
relations:
    related-to:
        - 54
        - 59
created: "2026-12-03"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 核实结果

临时库中 #1 blocks #2，永久延期 #2 后运行 done 1 --claim-next，输出 Claimed: #2；但 next 仍报告没有可执行任务。cmd/unblocked.go:24–49 使用 UnblockedBy 的结果不检查延期；cmd/next.go:64–72 会调用 DeferredOn。

## 修复计划与验收

1. 在 close/done 共用的建议入口结合 DeferredOn 筛选，使用同一时刻判断；保留其他依赖仍未解决的处理。不要把延期当成被阻塞，也不要更改显式 claim 的权限。
2. 测试两条命令和两个旗标：永久或未来延期不提示、不认领、不改文件；到期任务可认领；同批有延期和未延期候选时只考虑后者。

修复后运行适用的定向 Go 测试、`go test ./...` 和 `issues check`。
