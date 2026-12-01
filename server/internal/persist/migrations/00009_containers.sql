-- 容器（P2-S03；README §8.5；02_requirements/15 §6、§7、§15 的 container）。
-- 一个所有者每种容器一个；账号仓库归账号，其余归角色。容量是当前格数（随突破与扩展变化，数值来自配置）。
-- 宗门仓库（GUILD_WAREHOUSE）在宗门阶段由新迁移放开 kind 与所有者。
CREATE TABLE containers (
    container_id       bigint      PRIMARY KEY CHECK (container_id > 0),
    kind               text        NOT NULL
        CHECK (kind IN ('BAG', 'QUEST_BAG', 'EQUIPPED', 'CHAR_WAREHOUSE', 'ACCOUNT_WAREHOUSE')),
    owner_character_id bigint      NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    owner_account_id   bigint      NULL REFERENCES accounts (account_id) ON DELETE RESTRICT,
    capacity           integer     NOT NULL CHECK (capacity >= 0),
    version            bigint      NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    CHECK (CASE WHEN kind = 'ACCOUNT_WAREHOUSE'
                THEN owner_account_id IS NOT NULL AND owner_character_id IS NULL
                ELSE owner_character_id IS NOT NULL AND owner_account_id IS NULL END),
    -- 供 items 的组合外键引用：实例所在容器的种类与所有者必须与实例行一致。
    UNIQUE (container_id, kind),
    UNIQUE (container_id, kind, owner_character_id),
    UNIQUE (container_id, kind, owner_account_id)
);
CREATE UNIQUE INDEX containers_character_kind_uq ON containers (owner_character_id, kind)
    WHERE owner_character_id IS NOT NULL;
CREATE UNIQUE INDEX containers_account_kind_uq ON containers (owner_account_id, kind)
    WHERE owner_account_id IS NOT NULL;
