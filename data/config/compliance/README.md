# data/config/compliance

合规规则（CFG-COMPLIANCE）。归属：D（`docs/tasks/README.md`§2）。Schema 在 `data/schema/compliance/`（P0-D07），字段只写到 `06_data/04` 已列出的为止；没有字段清单的表是只有公共元数据的骨架，缺口见 `docs/tasks/ISSUES.md`。

## 正式数据由哪个阶段录入

- P8：`age_service_rules`、`official_calendar`、`privacy_versions`（FR-MINOR、NFR-COMP，模拟接口）；身份与儿童信息不是配置，不进仓库（`06_data/04`§11.3）

阶段与需求编号见 `docs/tasks/README.md`§1；录入前先读该阶段的任务文件。
