---
id: 72
title: Enforce the issue directory boundary before storage I/O
status: closed
priority: medium
labels:
    - security
    - bug
relations:
    related-to:
        - 13
        - 29
created: "2026-12-03"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 核实结果

安全快照 q_33635e3bd4893ecf 的 issue.go 路径标记没有定位到行。手工静态复核发现确切的防御缺口：internal/issue/store.go:63–86,115–148 没有在读取和保存 issue 文件前验证实际文件边界；internal/git/stage.go 的校验发生在保存之后，仅保护暂存。未运行利用或攻击验证。

## 修复计划与验收

1. 在 issue 存储层集中校验候选文件为预期目录下的普通文件，覆盖扫描、更新以及新建路径；检查 edit 的编辑器入口和保存路径是否也需要同一约束。保留 #29 约定的 .issues 根目录链接兼容性。
2. 使用临时目录做防御回归：非普通条目不作为普通 issue 读写，异常路径被拒绝且无额外写入，普通 issue 读写与暂存不变。不要限制 note/import 的显式输入路径或 export 的显式输出路径。

修复后运行适用的定向 Go 测试、`go test ./...` 和 `issues check`。
