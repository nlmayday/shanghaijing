-- 资产请求结果（P2-S03；README §8.4；05_technology/02 §1、§2）。
-- 同一角色同一 request_id 只有一条结果；拾取一个 request_id 带多件掉落，逐件一条（sub_key = 掉落 ID）。
-- 结果与业务变更同一事务写入，回滚即不存在。只存最终结果：FAILED_RETRYABLE 只在未提交时返回、
-- UNKNOWN 是调用方不知道，二者都不落库。retain_until 是结果保留到期的绝对时间。

-- 只追加表的守卫：拒绝 UPDATE 与 DELETE（已提交事实用新行纠正，05_technology/02 §1）。
CREATE FUNCTION shj_reject_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append-only: % rejected', TG_TABLE_NAME, TG_OP USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE TABLE asset_requests (
    character_id  bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    request_id    text        NOT NULL CHECK (request_id <> '' AND length(request_id) <= 128),
    sub_key       text        NOT NULL DEFAULT '',
    operation     text        NOT NULL CHECK (operation IN (
        'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
        'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
        'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
        'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
        'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP')),
    request_hash  text        NOT NULL CHECK (request_hash <> ''),
    status        text        NOT NULL CHECK (status IN ('SUCCESS', 'REJECTED', 'FAILED_FINAL')),
    error_code    text        NULL,
    result        bytea       NOT NULL,
    root_event_id text        NULL,
    config_hash   text        NOT NULL,
    accepted_at   timestamptz NOT NULL,
    committed_at  timestamptz NOT NULL,
    retain_until  timestamptz NOT NULL,
    PRIMARY KEY (character_id, request_id, sub_key),
    CHECK ((status = 'SUCCESS') = (error_code IS NULL)),
    CHECK (status <> 'SUCCESS' OR root_event_id IS NOT NULL),
    CHECK (retain_until > committed_at)
);
CREATE INDEX asset_requests_retain_idx ON asset_requests (retain_until);

-- 结果不改写；保留期满由清理任务按 retain_until 删除，所以只拦 UPDATE。
CREATE TRIGGER asset_requests_no_update BEFORE UPDATE ON asset_requests
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
