---
id: 51
title: Add issues version and inject the build version via ldflags
status: closed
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
closed: "2026-12-03"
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

## Note 2026-12-03

Closed: `issues version [--format text|json]` reports version, commit and Go build information, and cobra's --version/-v now works. version/commit are package-level vars in cmd/version.go injected by the Makefile via `-X github.com/steviee/git-issues/cmd.version=...`; they must stay var assigned to rootCmd.Version rather than const, or -X and the link step silently do nothing. rootCmd.Version is set to version plus commit only when commit is injected, because cobra only registers --version when Version is non-empty (the issue text assumed this came for free). --version reports exactly the link-time value; the debug.ReadBuildInfo fallback reads vcs.revision and vcs.modified and is reserved for `issues version`, so a plain `go build ./cmd/issues` still prints "issues version dev (dev)" while `issues version` falls back to Go's built-in VCS stamping as designed. A repo without tags needed a second fix: `git describe --tags --always --dirty` fails when no tag exists, which left VERSION empty and made --version error out. The Makefile now falls back to `git rev-parse --short HEAD` and then `dev`, so an untagged repo builds with the commit hash. --format json emits fixed fields version, commit, go_version, modified; there is no null. Unknown formats are rejected with the invalid format message. install reuses build, so the installed binary carries the same version. No tag is created and nothing is published; the release process itself stays with #35. Verified: plain `go build` gives `issues version dev`; `make build` gives `issues version c5c797c-dirty (c5c797c)`; `make build VERSION=v9.9.9 COMMIT=deadbee` gives `issues version v9.9.9 (deadbee)`; an untagged repo gives `issues version 54bb164 (54bb164)`; jq reads the JSON. README's Install section documents that make build carries the version and that a tagless repo falls back to the hash.
