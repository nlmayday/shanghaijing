# data/config/world

世界地图（CFG-WORLD）。归属：D（`docs/tasks/README.md`§2）。Schema 在 `data/schema/world/`（P0-D07），字段只写到 `06_data/04` 已列出的为止；没有字段清单的表是只有公共元数据的骨架，缺口见 `docs/tasks/ISSUES.md`。

## 正式数据由哪个阶段录入

- P0-D10：`spawn_groups` 只录刷新窗口与刷新池预算（`data/README.md`§8），地图与点位引用留空
- P0-D10：`caves` 洞天清单（DEC-2026-101，由临时表 `pk/caves` 迁来）录八座 PK 洞天的 `map_id`、`cave_tier`、`region_realm`；`maps` 还没有洞天地图，`map_id` 暂用洞天 ID、不加引用（ISS-129）；以后入场条件加在此表
- P1-D01：工程参数集 `params/WORLD-RUNTIME-V1`、`params/WORLD-NET-V1`（技术基线§4.1，ISS-039；Schema 在 `data/schema/world/params/`，P1-S02）
- P1-D02：地图烘焙的距离类规则参数集 `params/WORLD-MAP-RULES-V1`（`03_content/10`§6；步行时间上限 `02_requirements/09`§3.1，DEC-2026-111 跟进；`shj-mapbake` 直接读取，Schema 在 `data/schema/world/params/`）
- P1-D03 已录：`regions`（五行骨架）与 `maps` 的 w01；其余 `map_layers`、`portals` 与刷新组点位待 P1-D04 及以后。原计划：青丘外围白盒的 `regions`、`maps`、`map_layers`、`portals` 与刷新组点位（FR-WORLD-001、FR-MAP、FR-SPAWN）；坐标与几何只在地图源文件 `data/maps/<map_id>/map.yaml`（格式 `data/maps/README.md`，P1-S05），`maps.respawn_refs`、`maps.extraction_refs`、`spawn_groups.points` 只写点位 ID（DEC-2026-107③）；安全区（DEC-2026-082 的 `safe_zones`）写在地图源文件里，不建配置表
- P2：山海城、青丘外围（完整）、黑水泽；P3：赤炎山；P4：四座黄/玄级洞天的 `instance_rules`；P7：其余地图、洞天、团队首领实例与 `world_events`

阶段与需求编号见 `docs/tasks/README.md`§1；录入前先读该阶段的任务文件。
