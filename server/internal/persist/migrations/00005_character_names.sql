-- 角色名占用（P1-B01；README §5.5；15§3.1 服务器唯一）。主键为归一化名称。
CREATE TABLE character_names (
    name_norm    text        PRIMARY KEY,
    character_id bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    display_name text        NOT NULL,
    held_since   timestamptz NOT NULL,
    release_at   timestamptz NULL
);
CREATE INDEX character_names_character_idx ON character_names (character_id);
