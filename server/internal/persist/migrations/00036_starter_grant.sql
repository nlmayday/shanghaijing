-- 临时出生装（ISS-305①，总指挥 2026-12-14；README §8.4、§8.6、§8.10.2）。
-- AssetOperation 加服务端内部命令 STARTER_GRANT（31），两张请求结果表的 operation 取值随 proto 枚举补上；
-- 来源分类加 STARTER（SourceClass 13，不是测试标记）；发放前按账本判断“已经发过”，给 item_events 的
-- STARTER_GRANT 行按 business_id 建部分索引。只放宽取值、加索引，已有行不受影响。
ALTER TABLE asset_requests DROP CONSTRAINT asset_requests_operation_check;
ALTER TABLE asset_requests ADD CONSTRAINT asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT'));

ALTER TABLE account_asset_requests DROP CONSTRAINT account_asset_requests_operation_check;
ALTER TABLE account_asset_requests ADD CONSTRAINT account_asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT'));

ALTER TABLE items DROP CONSTRAINT items_source_class_check;
ALTER TABLE items ADD CONSTRAINT items_source_class_check CHECK (source_class IN (
    'NATURAL', 'AUTO', 'QUEST', 'CRAFT', 'STORE', 'ACTIVITY', 'SOCIAL', 'PAYMENT', 'GM',
    'COMPENSATION', 'MIGRATION', 'TEST', 'STARTER'));

CREATE INDEX item_events_starter_idx ON item_events (business_id) WHERE business_type = 'STARTER_GRANT';
