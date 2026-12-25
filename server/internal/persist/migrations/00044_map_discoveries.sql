-- 地图发现（总指挥 2026-12-25；02_requirements/09§7 地图迷雾按角色永久记录、15§11 世界地图显示已发现区域；ISS-321 进图即发现）。
-- 一个角色一张地图一行，主键 (character_id, map_id) 即“只记一次”；写入是 ON CONFLICT DO NOTHING。
-- 区域由世界按 world/maps.region_id 从地图推出，不存表。不是资产，不写账本、不带请求 ID。只追加。
CREATE TABLE map_discoveries (
    character_id  bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    map_id        text        NOT NULL CHECK (map_id <> ''),
    discovered_at timestamptz NOT NULL,
    PRIMARY KEY (character_id, map_id)
);

CREATE TRIGGER map_discoveries_append_only BEFORE UPDATE OR DELETE ON map_discoveries
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();

-- 回填库里已知角色进过的地图：存档所在地图与已激活界碑所在地图，时间取最早的已知时间。
INSERT INTO map_discoveries (character_id, map_id, discovered_at)
SELECT character_id, map_id, min(at)
FROM (
    SELECT character_id, map_id, snapshot_at AS at FROM character_world_state WHERE map_id <> ''
    UNION ALL
    SELECT character_id, map_id, discovered_at AS at FROM landmark_discoveries
) AS known
GROUP BY character_id, map_id;
