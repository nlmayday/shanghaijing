-- 物品实例与堆叠批次的位置、所有者与来源（P2-S03；README §8.6；05_technology/02 §3；
-- 02_requirements/15 §5、§15 的 item_location）。
-- 一行一个实例或堆叠批次，位置只在这一行：主键挡住“同一实例写第二行”，下面的 CHECK 挡住
-- “一行同时指向容器与地面/托管”，唯一索引挡住“两个实例占同一格或同一件地面掉落”。
-- 装备的生成输入（07 §15.1）在 equipment_instances（B 线 P2-B01 落地，一对一引用本表）。
-- 位置枚举照 §3 全量建；容器类位置的 container_kind 必须与位置对应，宗门仓库要等 containers 放开。
-- expires_at：有时限物品到期的绝对时间。
CREATE TABLE items (
    item_id                    bigint      PRIMARY KEY CHECK (item_id > 0),
    kind                       text        NOT NULL CHECK (kind IN ('EQUIPMENT', 'STACK')),
    template_id                text        NOT NULL CHECK (template_id <> ''),
    amount                     bigint      NOT NULL CHECK (amount > 0),
    binding                    text        NOT NULL CHECK (binding IN ('UNBOUND', 'CHARACTER', 'ACCOUNT')),
    bound_owner_id             bigint      NULL,
    source_class               text        NOT NULL CHECK (source_class IN (
        'NATURAL', 'AUTO', 'QUEST', 'CRAFT', 'STORE', 'ACTIVITY', 'SOCIAL', 'PAYMENT', 'GM',
        'COMPENSATION', 'MIGRATION', 'TEST')),
    test_marked                boolean     GENERATED ALWAYS AS (source_class IN ('GM', 'TEST')) STORED,
    root_event_id              text        NOT NULL CHECK (root_event_id <> ''),
    replaces_item_id           bigint      NULL REFERENCES items (item_id) ON DELETE RESTRICT,
    source_event_id            text        NULL,
    source_map_id              text        NULL,
    source_region              text        NULL,
    source_monster_template_id text        NULL,
    location                   text        NOT NULL CHECK (location IN (
        'GROUND', 'BAG', 'EQUIPPED', 'CHAR_WAREHOUSE', 'ACCOUNT_WAREHOUSE', 'MAIL_ESCROW', 'MARKET_ESCROW',
        'DIRECT_TRADE_ESCROW', 'GUILD_WAREHOUSE', 'PARTY_LOOT_ESCROW', 'NPC_BUYBACK_ESCROW', 'PENDING_CLAIM',
        'CRAFT_ESCROW', 'RISK_ESCROW', 'BREAKTHROUGH_ESCROW', 'GM_ISOLATION', 'CONSUMED', 'DESTROYED')),
    container_id               bigint      NULL,
    container_kind             text        NULL,
    slot                       integer     NULL CHECK (slot >= 0),
    equip_slot                 text        NULL CHECK (equip_slot <> ''),
    location_ref_id            bigint      NULL CHECK (location_ref_id > 0),
    owner_character_id         bigint      NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    owner_account_id           bigint      NULL REFERENCES accounts (account_id) ON DELETE RESTRICT,
    locked                     boolean     NOT NULL DEFAULT false,
    expires_at                 timestamptz NULL,
    version                    bigint      NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at                 timestamptz NOT NULL,
    updated_at                 timestamptz NOT NULL,

    CONSTRAINT items_single_piece CHECK (kind <> 'EQUIPMENT' OR amount = 1),
    CONSTRAINT items_binding_owner CHECK ((binding = 'UNBOUND') = (bound_owner_id IS NULL)),
    -- 位置形状：容器类位置只有容器，托管与地面只有引用（地面掉落、业务单、案件 ID），终态两者皆无。
    CONSTRAINT items_one_location CHECK (CASE
        WHEN location IN ('BAG', 'EQUIPPED', 'CHAR_WAREHOUSE', 'ACCOUNT_WAREHOUSE', 'GUILD_WAREHOUSE')
            THEN container_id IS NOT NULL AND location_ref_id IS NULL
        WHEN location IN ('CONSUMED', 'DESTROYED')
            THEN container_id IS NULL AND location_ref_id IS NULL
        ELSE container_id IS NULL AND location_ref_id IS NOT NULL END),
    CONSTRAINT items_container_kind CHECK ((container_id IS NULL) = (container_kind IS NULL)),
    CONSTRAINT items_location_matches_container CHECK (container_kind IS NULL OR
        (location, container_kind) IN (('BAG', 'BAG'), ('BAG', 'QUEST_BAG'), ('EQUIPPED', 'EQUIPPED'),
            ('CHAR_WAREHOUSE', 'CHAR_WAREHOUSE'), ('ACCOUNT_WAREHOUSE', 'ACCOUNT_WAREHOUSE'),
            ('GUILD_WAREHOUSE', 'GUILD_WAREHOUSE'))),
    -- 格位：穿戴位按部位 ID，其余容器按格序号，不在容器里两者皆无。
    -- 用 IS [NOT] DISTINCT FROM，避免 container_kind 为 NULL 时整条 CHECK 得 NULL 而放行。
    CONSTRAINT items_slot_shape CHECK (
        (container_id IS NULL AND slot IS NULL AND equip_slot IS NULL)
        OR (container_kind IS NOT DISTINCT FROM 'EQUIPPED' AND equip_slot IS NOT NULL AND slot IS NULL)
        OR (container_id IS NOT NULL AND container_kind IS DISTINCT FROM 'EQUIPPED'
            AND slot IS NOT NULL AND equip_slot IS NULL)),
    -- 所有者：最多一个；角色容器归角色，账号仓库归账号；地面、队内分配、宗门仓库与终态可以没有。
    CONSTRAINT items_single_owner CHECK (owner_character_id IS NULL OR owner_account_id IS NULL),
    CONSTRAINT items_owner_present CHECK (
        location IN ('GROUND', 'PARTY_LOOT_ESCROW', 'GUILD_WAREHOUSE', 'CONSUMED', 'DESTROYED')
        OR owner_character_id IS NOT NULL OR owner_account_id IS NOT NULL),
    CONSTRAINT items_character_container_owner CHECK (
        location NOT IN ('BAG', 'EQUIPPED', 'CHAR_WAREHOUSE') OR owner_character_id IS NOT NULL),
    CONSTRAINT items_account_container_owner CHECK (
        location <> 'ACCOUNT_WAREHOUSE' OR owner_account_id IS NOT NULL),

    FOREIGN KEY (container_id, container_kind) REFERENCES containers (container_id, kind) ON DELETE RESTRICT,
    FOREIGN KEY (container_id, container_kind, owner_character_id)
        REFERENCES containers (container_id, kind, owner_character_id) ON DELETE RESTRICT,
    FOREIGN KEY (container_id, container_kind, owner_account_id)
        REFERENCES containers (container_id, kind, owner_account_id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX items_container_slot_uq ON items (container_id, slot) WHERE slot IS NOT NULL;
CREATE UNIQUE INDEX items_equip_slot_uq ON items (container_id, equip_slot) WHERE equip_slot IS NOT NULL;
-- 一件地面掉落、一条回购条目各只对应一个实例；邮件、市场等托管单可以带多件。
CREATE UNIQUE INDEX items_single_ref_uq ON items (location, location_ref_id)
    WHERE location IN ('GROUND', 'NPC_BUYBACK_ESCROW');
CREATE INDEX items_owner_character_idx ON items (owner_character_id)
    WHERE location NOT IN ('CONSUMED', 'DESTROYED');
CREATE INDEX items_owner_account_idx ON items (owner_account_id)
    WHERE location NOT IN ('CONSUMED', 'DESTROYED');
CREATE INDEX items_location_ref_idx ON items (location, location_ref_id) WHERE location_ref_id IS NOT NULL;
