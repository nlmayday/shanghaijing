-- 任务手动置顶顺序（P2-B13c；README §8.10.19；02_requirements/14 §3 表下“玩家可手动置顶”；ISS-326）。
-- 一个角色一行，只存置顶顺序：quest_instance_ids 按玩家要的顺序列出任务实例 ID（一维、不含空值、不重复）。
-- 条数上限（QUEST-LIMITS-V1 hud_pin_max）与“只能是本角色进行中、占任务栏的任务”由服务端校验，不写进 CHECK；
-- 任务完成或放弃后读时自动略过（实例 ID 不会再进行中，重接是新实例），下次设置时随整份替换去掉。
-- 空数组即没有手动置顶。
-- 守卫：不许删除；角色不许改；每次更新 version 上升。违反一律 restrict_violation。
CREATE FUNCTION shj_int8_array_distinct(a bigint[]) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
    SELECT count(*) = count(DISTINCT x) FROM unnest(a) AS x
$$;

CREATE TABLE quest_pins (
    character_id       bigint      PRIMARY KEY REFERENCES characters (character_id) ON DELETE RESTRICT,
    quest_instance_ids bigint[]    NOT NULL,
    version            bigint      NOT NULL CHECK (version >= 1),
    updated_at         timestamptz NOT NULL,
    CONSTRAINT quest_pins_ids_ck CHECK (
        array_ndims(quest_instance_ids) IS NULL OR (array_ndims(quest_instance_ids) = 1
        AND array_position(quest_instance_ids, NULL) IS NULL
        AND shj_int8_array_distinct(quest_instance_ids)))
);

CREATE FUNCTION shj_quest_pins_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'quest pins of % cannot be deleted', OLD.character_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.character_id IS DISTINCT FROM OLD.character_id THEN
        RAISE EXCEPTION 'quest pins of % moved', OLD.character_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.version <= OLD.version THEN
        RAISE EXCEPTION 'quest pins of % version must rise', OLD.character_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER quest_pins_guard BEFORE UPDATE OR DELETE ON quest_pins
    FOR EACH ROW EXECUTE FUNCTION shj_quest_pins_guard();

-- AssetOperation 加 QUEST_PIN_SET（34），两张请求结果表的 operation 取值随 proto 枚举补上；只放宽取值。
ALTER TABLE asset_requests DROP CONSTRAINT asset_requests_operation_check;
ALTER TABLE asset_requests ADD CONSTRAINT asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT', 'HOTBAR_WRITE', 'TUTORIAL_GRANT', 'QUEST_PIN_SET'));

ALTER TABLE account_asset_requests DROP CONSTRAINT account_asset_requests_operation_check;
ALTER TABLE account_asset_requests ADD CONSTRAINT account_asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT', 'HOTBAR_WRITE', 'TUTORIAL_GRANT', 'QUEST_PIN_SET'));
