-- 账号级资产命令的请求结果（P2-B03；README §8.4.1；DEC-2026-163①；05_technology/02 §2）。
-- request_id 按发起者唯一：角色发起的命令在 asset_requests 按 (character_id, request_id)，
-- 账号级命令（账号仓库、删除与恢复角色、账号设置）在本表按 (account_id, request_id)，
-- 客户端生成的串挡不住别的账号或角色的命令。列、只存最终结果、不改写的规则与 asset_requests 相同。
CREATE TABLE account_asset_requests (
    account_id    bigint      NOT NULL REFERENCES accounts (account_id) ON DELETE RESTRICT,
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
    PRIMARY KEY (account_id, request_id, sub_key),
    CHECK ((status = 'SUCCESS') = (error_code IS NULL)),
    CHECK (status <> 'SUCCESS' OR root_event_id IS NOT NULL),
    CHECK (retain_until > committed_at)
);
CREATE INDEX account_asset_requests_retain_idx ON account_asset_requests (retain_until);

-- 结果不改写；保留期满由清理任务按 retain_until 删除，所以只拦 UPDATE。
CREATE TRIGGER account_asset_requests_no_update BEFORE UPDATE ON account_asset_requests
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
