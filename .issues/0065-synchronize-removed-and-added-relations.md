---
id: 65
title: Synchronize removed and added relations during JSONL import
status: closed
priority: high
labels:
    - bug
    - cli
relations:
    related-to:
        - 52
        - 47
created: "2026-12-03"
updated: "2026-12-04"
closed: "2026-12-04"
---

## 核实结果

临时库实测：#1 blocks #2 后导入同 ID、同标题且日期更新、但不含该边的 #1，导入显示 Updated；随后 issues check 报 #2 仍保留 depends-on #1。cmd/import.go:210–219 先写来源，syncImportRelations（262–287）只补反向边，且未遍历 duplicates。现有导入测试只覆盖向已存在目标添加依赖。

## 修复计划与验收

1. 对已有 issue 计算旧、新关系差异，对称更新四种关系的反向边；保持 SaveRaw 的日期语义。
2. 在保存前复用关系校验，拒绝新增自环和依赖环；目标文件保存失败时不能留下部分已落盘的该条记录。保留逐行错误和后续行处理约定。
3. 扩展 cmd/export_import_cli_test.go：添加、移除、duplicates、拒绝环及写入失败；成功场景 issues check 无不对称关系，失败场景检查相关文件及索引未变化。

修复后运行适用的定向 Go 测试、`go test ./...` 和 `issues check`。
