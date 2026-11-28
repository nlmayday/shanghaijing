# data/config/commerce

商业（CFG-COMMERCE）。归属：D（`docs/tasks/README.md`§2）。Schema 在 `data/schema/commerce/`（P0-D07），字段只写到 `06_data/04` 已列出的为止；没有字段清单的表是只有公共元数据的骨架，缺口见 `docs/tasks/ISSUES.md`。

## 正式数据由哪个阶段录入

- P0-D08：`monthly_pass` 只录修行加成相关字段（`data/README.md`§8）
- P8：`sku`、`price_regions`、`entitlements`、`refunds`、`public_blessing`、`cosmetics` 与 `monthly_pass` 其余字段（FR-PAY，模拟支付）

阶段与需求编号见 `docs/tasks/README.md`§1；录入前先读该阶段的任务文件。
