-- 位置类事务（P2-S04；P2-A14 他方请求；README §8.13；05_technology/02§1.1 失败处理第 4、5 条）。
-- character_relocations：每次提交的换图一行，主键 (character_id, request_id) 即幂等键，
-- 重放读这一行返回首次结果。first_arrival 是本次提交时目的图是否首次到达。
-- character_map_arrivals：角色到过的地图（地图迷雾与界碑发现的前提），一图一行。
-- 两表都只追加。
CREATE TABLE character_relocations (
    character_id  bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    request_id    text        NOT NULL CHECK (request_id <> '' AND length(request_id) <= 128),
    reason        text        NOT NULL CHECK (reason IN ('TELEPORT', 'REGION_EXIT', 'RECALL', 'RESPAWN', 'GM')),
    from_map_id   text        NOT NULL,
    to_map_id     text        NOT NULL CHECK (to_map_id <> ''),
    portal_id     text        NOT NULL DEFAULT '',
    pos_x_mm      integer     NOT NULL CHECK (pos_x_mm >= 0),
    pos_y_mm      integer     NOT NULL CHECK (pos_y_mm >= 0),
    first_arrival boolean     NOT NULL,
    committed_at  timestamptz NOT NULL,
    PRIMARY KEY (character_id, request_id)
);

CREATE TRIGGER character_relocations_append_only BEFORE UPDATE OR DELETE ON character_relocations
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();

CREATE TABLE character_map_arrivals (
    character_id     bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    map_id           text        NOT NULL CHECK (map_id <> ''),
    first_arrived_at timestamptz NOT NULL,
    request_id       text        NOT NULL CHECK (request_id <> ''),
    PRIMARY KEY (character_id, map_id)
);

CREATE TRIGGER character_map_arrivals_append_only BEFORE UPDATE OR DELETE ON character_map_arrivals
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
