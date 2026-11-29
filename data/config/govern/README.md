# data/config/govern

举报处罚与反作弊（CFG-GOVERN）。归属：D（`docs/tasks/README.md`§2）。Schema 在 `data/schema/govern/`（P0-D07），字段只写到 `06_data/04` 已列出的为止；没有字段清单的表是只有公共元数据的骨架，缺口见 `docs/tasks/ISSUES.md`。

## 正式数据由哪个阶段录入

- P1：`anti_cheat_rules` 的移动与限流部分（FR-MOVE，P1-D01 已录）
- P8：`report_types`、`sanctions`、`sanction_limits`、`appeals`、`retention`（FR-REPORT、FR-CS）；P9：反作弊全量（NFR-SEC）

阶段与需求编号见 `docs/tasks/README.md`§1；录入前先读该阶段的任务文件。
