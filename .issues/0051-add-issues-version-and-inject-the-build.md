---
id: 51
title: Add issues version and inject the build version via ldflags
status: open
priority: high
labels:
    - enhancement
    - from-beads
    - batch-1
    - tooling
relations:
    related-to:
        - 35
        - 61
created: "2026-12-03"
updated: "2026-12-03"
---

## 来源
beads 的 bd version / bd info。关联既有 issue #35（Define version tagging and a release process，in-progress）。

## 背景
cmd/issues/main.go 只有 cmd.Execute()；cmd/root.go 没有 Version 字段；Makefile 的 build 目标没有 ldflags。cobra 原生支持 --version 与 version 子命令，这是标准做法。

## 实现步骤
1. cmd/root.go 增加包级变量 version = "dev" 与 commit = "none"，设置 rootCmd.Version = version + " (" + commit + ")"。
2. 启动时若 version 为 dev，可尝试 debug.ReadBuildInfo() 读取 vcs.revision 与 vcs.time 作为兜底（Go 1.18+ 已内置，无需新依赖）。
3. Makefile 的 build 目标注入：
   - VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
   - go build -ldflags "-X github.com/steviee/git-issues/cmd.version=$(VERSION)" -o issues ./cmd/issues
4. 注意变量必须位于 cmd 包且不可被内联优化掉的路径上（直接赋给 rootCmd.Version 即可）。
5. install 目标复用 build，避免版本不一致。
6. 在 README 的 Install 段说明 make build 会带上版本。

## 涉及文件
- cmd/root.go
- cmd/issues/main.go（如走 BuildInfo 兜底）
- Makefile
- README.md
- cmd/cli_test.go 或新增 version 测试

## 验收标准
- [ ] go build ./cmd/issues 后 ./issues --version 输出 dev。
- [ ] make build 后输出 git describe 的结果。
- [ ] 无 tag 的仓库输出 commit hash，不报错。
- [ ] go test ./... 通过。

## 测试
- 单测断言 rootCmd.Version 非空；ldflags 行为在 CI 中用 make build 粗验。

## 注意
不要自动打 tag 或发布；#35 负责 release 流程本身，本 issue 只接上版本号管道。
