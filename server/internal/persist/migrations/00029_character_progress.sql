-- 角色成长（README §8.10.5；草案归 P2-B09，P2-B06 先落地：击杀修为分录要记前后值）。
-- 一个角色一行；没有行等于节点 1、修为 0，第一次入账时建行。cultivation 是当前节点内修为。
-- 节点推进、突破与容量加成由 P2-B09 在本表上实现；P2-B06 只累加修为，不推进节点。
CREATE TABLE character_progress (
    character_id               bigint      PRIMARY KEY REFERENCES characters (character_id) ON DELETE RESTRICT,
    realm_node                 smallint    NOT NULL DEFAULT 1 CHECK (realm_node >= 1),
    cultivation                bigint      NOT NULL DEFAULT 0 CHECK (cultivation >= 0),
    node_reached               jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(node_reached) = 'array'),
    breakthrough_bonus_applied smallint[]  NOT NULL DEFAULT '{}',
    version                    bigint      NOT NULL DEFAULT 0 CHECK (version >= 0),
    updated_at                 timestamptz NOT NULL
);
