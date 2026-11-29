-- 角色世界态快照（P1-B01；README §5.6；05_technology/02§1.1“世界态”）。冷却存到期 Unix 毫秒。
CREATE TABLE character_world_state (
    character_id bigint      PRIMARY KEY REFERENCES characters (character_id) ON DELETE RESTRICT,
    map_id       text        NOT NULL,
    pos_x_mm     integer     NOT NULL CHECK (pos_x_mm >= 0),
    pos_y_mm     integer     NOT NULL CHECK (pos_y_mm >= 0),
    hp           bigint      NOT NULL CHECK (hp >= 0),
    mp           bigint      NOT NULL CHECK (mp >= 0),
    cooldowns    jsonb       NOT NULL DEFAULT '{}',
    snapshot_at  timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL
);
