-- 角色删除与恢复、账号设置（P2-B16；README §8.10.17、§8.10.18；02_requirements/15§3.3、§12.1、§15）。
-- 回收期、次数上限、名称保留期都从配置 account/deletion 读，不写进 CHECK。

-- 回收期中的角色仍占原槽位，回收期内该槽不能新建角色（DEC-2026-159⑦，ISS-210）；永久删除后槽位释放。
DROP INDEX characters_active_slot_uq;
CREATE UNIQUE INDEX characters_held_slot_uq ON characters (account_id, slot)
    WHERE lifecycle IN ('ACTIVE', 'PENDING_DELETE');

-- 每次发起删除一行：回收期结束的绝对时刻、结果（恢复或永久删除）；“30 日内最多 3 次”按 (account_id, requested_at) 计数。
CREATE TABLE character_deletions (
    deletion_id        bigint      PRIMARY KEY CHECK (deletion_id > 0),
    account_id         bigint      NOT NULL REFERENCES accounts (account_id) ON DELETE RESTRICT,
    character_id       bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    request_id         text        NOT NULL CHECK (request_id <> ''),
    requested_at       timestamptz NOT NULL,
    purge_at           timestamptz NOT NULL,
    outcome            text        NOT NULL DEFAULT 'PENDING' CHECK (outcome IN ('PENDING', 'RESTORED', 'PURGED')),
    restore_request_id text        NULL CHECK (restore_request_id <> ''),
    resolved_at        timestamptz NULL,
    CHECK (purge_at > requested_at),
    CHECK ((outcome = 'PENDING') = (resolved_at IS NULL)),
    CHECK ((outcome = 'RESTORED') = (restore_request_id IS NOT NULL)),
    UNIQUE (account_id, request_id)
);
CREATE UNIQUE INDEX character_deletions_pending_uq ON character_deletions (character_id) WHERE outcome = 'PENDING';
CREATE UNIQUE INDEX character_deletions_restore_uq ON character_deletions (account_id, restore_request_id)
    WHERE restore_request_id IS NOT NULL;
CREATE INDEX character_deletions_quota_idx ON character_deletions (account_id, requested_at);
CREATE INDEX character_deletions_due_idx ON character_deletions (purge_at) WHERE outcome = 'PENDING';

-- 账号同步类设置（设备类不上传）。account_settings 是每个账号一行的头：整体乐观版本（SettingsView.version）
-- 与结构版本；settings 每个键一行，值是 JSON 标量（布尔、整数、字符串）。
CREATE TABLE account_settings (
    account_id     bigint      PRIMARY KEY REFERENCES accounts (account_id) ON DELETE RESTRICT,
    version        bigint      NOT NULL CHECK (version > 0),
    schema_version integer     NOT NULL CHECK (schema_version > 0),
    updated_at     timestamptz NOT NULL
);

CREATE TABLE settings (
    account_id     bigint      NOT NULL REFERENCES account_settings (account_id) ON DELETE RESTRICT,
    key            text        NOT NULL CHECK (key ~ '^[a-z][a-z0-9_.-]*$'),
    value          jsonb       NOT NULL CHECK (jsonb_typeof(value) IN ('boolean', 'number', 'string')),
    schema_version integer     NOT NULL CHECK (schema_version > 0),
    updated_at     timestamptz NOT NULL,
    PRIMARY KEY (account_id, key)
);

-- 快捷栏布局（总指挥 2026-12-15 合同变更）：每个角色一行，整份替换；slots 是只列有内容格子的 JSON 数组
-- （{bar, slot, skill_id | item_template_id}），格数上限与 ID 合法性由服务端按配置校验，不写进 CHECK。
CREATE TABLE character_hotbars (
    character_id   bigint      PRIMARY KEY REFERENCES characters (character_id) ON DELETE RESTRICT,
    version        bigint      NOT NULL CHECK (version > 0),
    schema_version integer     NOT NULL CHECK (schema_version > 0),
    slots          jsonb       NOT NULL CHECK (jsonb_typeof(slots) = 'array'),
    updated_at     timestamptz NOT NULL
);

-- AssetOperation 加 HOTBAR_WRITE（32），两张请求结果表的 operation 取值随 proto 枚举补上；只放宽取值。
ALTER TABLE asset_requests DROP CONSTRAINT asset_requests_operation_check;
ALTER TABLE asset_requests ADD CONSTRAINT asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT', 'HOTBAR_WRITE'));

ALTER TABLE account_asset_requests DROP CONSTRAINT account_asset_requests_operation_check;
ALTER TABLE account_asset_requests ADD CONSTRAINT account_asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT', 'HOTBAR_WRITE'));
