# data/config/social

社会系统（CFG-SOCIAL）。归属：D（`docs/tasks/README.md`§2）。Schema 在 `data/schema/social/`（P0-D07），字段只写到 `06_data/04` 已列出的为止；没有字段清单的表是只有公共元数据的骨架，缺口见 `docs/tasks/ISSUES.md`。

## 正式数据由哪个阶段录入

- P4：组队 `party`、队内竞价 `party_bid_rules`（FR-PARTY）
- P6：宗门 `guild_roles`、`guild_warehouse_rules`、`guild_dividend_rules`，灵脉 `vein_matches`、`vein_tax_rules`，`guild_duel_rules`，游侠 `ranger_contracts`、`ranger_shop_offers`，`relations`（FR-SOCIAL、FR-GUILD、FR-VEIN、FR-RANGER）

阶段与需求编号见 `docs/tasks/README.md`§1；录入前先读该阶段的任务文件。
