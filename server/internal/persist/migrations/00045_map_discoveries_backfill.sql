-- 地图发现第二次回填（总指挥 2026-12-25，ISS-321 补充裁决）。00044 只回填了存档地图与已激活界碑所在地图，
-- 角色在 00044 之前走过的其余地图没有记上（实机：train 走过 w01、town01 却显示为迷雾）。
-- 本迁移按两条规则补齐，只插入缺的行（ON CONFLICT DO NOTHING），已有行保留首次时间，可重复执行。
-- ① 默认已发现：出生图 w01 与主城 town01，对每个角色都有，时间取建角时间。
--    取值与配置 NEW-CHARACTER-SPAWN-V1 的 new_character_spawn.map_id、hub_map_id 一致（迁移读不到配置，按落地时的值写）；
--    之后世界在每次进入世界时按配置补写缺的默认图。
-- ② 库里能证明进过的地图：存档地图；已激活界碑所在地图；首次到达记录（被补偿回滚的那次除外）；
--    已提交的位置事务的目的图（作废的、被补偿回滚的除外）与出发图（补偿事务的除外）；角色本人归属的击杀结算所在地图。
--    test_ 开头的试验场地图不是世界地图，不写。地面掉落的拾取者都已有同图的击杀或到达记录，不另取。
INSERT INTO map_discoveries (character_id, map_id, discovered_at)
SELECT character_id, map_id, min(at)
FROM (
    SELECT character_id, 'w01' AS map_id, created_at AS at FROM characters
    UNION ALL
    SELECT character_id, 'town01', created_at FROM characters
    UNION ALL
    SELECT character_id, map_id, snapshot_at FROM character_world_state
    UNION ALL
    SELECT character_id, map_id, discovered_at FROM landmark_discoveries
    UNION ALL
    SELECT a.character_id, a.map_id, a.first_arrived_at FROM character_map_arrivals a
    WHERE NOT EXISTS (
        SELECT 1 FROM character_relocations r
        WHERE r.character_id = a.character_id AND r.request_id = a.request_id || ':rollback' AND r.compensation
    )
    UNION ALL
    SELECT t.character_id, t.to_map_id, t.committed_at FROM character_relocations t
    WHERE NOT t.voided AND NOT EXISTS (
        SELECT 1 FROM character_relocations r
        WHERE r.character_id = t.character_id AND r.request_id = t.request_id || ':rollback' AND r.compensation
    )
    UNION ALL
    SELECT character_id, from_map_id, committed_at FROM character_relocations WHERE NOT compensation
    UNION ALL
    SELECT owner_character_id, map_id, killed_at FROM kill_settlements
    WHERE owner_kind = 'CHARACTER' AND owner_character_id IS NOT NULL
) AS known
WHERE map_id <> '' AND map_id NOT LIKE 'test\_%'
GROUP BY character_id, map_id
ON CONFLICT (character_id, map_id) DO NOTHING;
