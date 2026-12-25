-- GM 为测试账号的角色设置境界节点（P2-S06b，总指挥 2026-12-25；README §8.16）的审计行：
-- 资产命令 GM_SET_REALM_NODE 在同一事务里写一行，记操作者、时刻、角色、账号、节点从几到几与配置哈希。
-- 按 (character_id, request_id) 唯一，同一请求只记一次（重发返回原结果时据此给出原来的 from、to）。只增不改不删。
CREATE TABLE gm_realm_node_sets (
    character_id bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    request_id   text        NOT NULL CHECK (request_id <> ''),
    account_id   bigint      NOT NULL CHECK (account_id > 0),
    operator     text        NOT NULL CHECK (operator <> ''),
    node_from    smallint    NOT NULL CHECK (node_from >= 1),
    node_to      smallint    NOT NULL CHECK (node_to >= 1),
    config_hash  text        NOT NULL CHECK (config_hash <> ''),
    set_at       timestamptz NOT NULL,
    PRIMARY KEY (character_id, request_id)
);

CREATE TRIGGER gm_realm_node_sets_append_only BEFORE UPDATE OR DELETE ON gm_realm_node_sets
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();

-- AssetOperation 加 GM_SET_REALM_NODE（35），两张请求结果表的 operation 取值随 proto 枚举补上；只放宽取值。
ALTER TABLE asset_requests DROP CONSTRAINT asset_requests_operation_check;
ALTER TABLE asset_requests ADD CONSTRAINT asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT', 'HOTBAR_WRITE', 'TUTORIAL_GRANT', 'QUEST_PIN_SET', 'GM_SET_REALM_NODE'));

ALTER TABLE account_asset_requests DROP CONSTRAINT account_asset_requests_operation_check;
ALTER TABLE account_asset_requests ADD CONSTRAINT account_asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT', 'HOTBAR_WRITE', 'TUTORIAL_GRANT', 'QUEST_PIN_SET', 'GM_SET_REALM_NODE'));
