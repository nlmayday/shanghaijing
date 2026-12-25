-- 教学进度（P2-B15；README §8.10.16；02_requirements/14 §7.2、§7.3；07_qa/02 CORE-002、CORE-009）。
-- 一个角色一条教学一行：当前步骤（step 为配置的 order，从 1 起）、本步开始时刻（重连回到本步的安全检查点）、
-- 第几轮（attempt，重看加一）与是否在重看（replay）。
-- 账号级“完成过强制教学”= 本账号任一角色该教学行 completed_at 非空（部分索引）。行不删除，删除角色不重置完成标记。
-- completed_at、skipped_at：第一次完成、第一次跳过的时刻，写入后不改；重看结束或退出重看时状态回到原结果。
-- grant_request_id：教学交付（第三步门派武器）或一键跳过发放的资产命令请求号，一个角色只有一次，写入后不改。
-- last_request_id、last_kind：最近一次单项跳过或重看命令的请求号与种类，同一请求号重复提交回原回执。
-- 守卫：不许删除；角色、教学、账号、开始时刻不许改；completed_at、skipped_at、grant_request_id 一旦非空不许改；
-- 每次更新 version 上升。违反一律 restrict_violation。
CREATE TABLE tutorial_progress (
    character_id     bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    tutorial_id      text        NOT NULL CHECK (tutorial_id <> ''),
    account_id       bigint      NOT NULL REFERENCES accounts (account_id) ON DELETE RESTRICT,
    state            text        NOT NULL CHECK (state IN ('ACTIVE', 'COMPLETED', 'SKIPPED')),
    step             smallint    NOT NULL CHECK (step >= 1),
    attempt          integer     NOT NULL CHECK (attempt >= 1),
    replay           boolean     NOT NULL DEFAULT false,
    step_started_at  timestamptz NOT NULL,
    started_at       timestamptz NOT NULL,
    completed_at     timestamptz NULL,
    skipped_at       timestamptz NULL,
    finished_at      timestamptz NULL,
    grant_request_id text        NULL CHECK (grant_request_id <> '' AND length(grant_request_id) <= 128),
    last_request_id  text        NULL CHECK (last_request_id <> '' AND length(last_request_id) <= 128),
    last_kind        text        NULL CHECK (last_kind IN ('SKIP_ITEM', 'REPLAY')),
    version          bigint      NOT NULL CHECK (version >= 1),
    updated_at       timestamptz NOT NULL,
    PRIMARY KEY (character_id, tutorial_id),
    CHECK ((state = 'ACTIVE') = (finished_at IS NULL)),
    CHECK (state <> 'COMPLETED' OR completed_at IS NOT NULL),
    CHECK (state <> 'SKIPPED' OR skipped_at IS NOT NULL),
    CHECK (NOT replay OR attempt > 1),
    CHECK ((last_request_id IS NULL) = (last_kind IS NULL))
);
CREATE INDEX tutorial_progress_account_done_idx ON tutorial_progress (account_id, tutorial_id)
    WHERE completed_at IS NOT NULL;

CREATE FUNCTION shj_tutorial_progress_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'tutorial progress % % cannot be deleted', OLD.character_id, OLD.tutorial_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.character_id, NEW.tutorial_id, NEW.account_id, NEW.started_at)
        IS DISTINCT FROM (OLD.character_id, OLD.tutorial_id, OLD.account_id, OLD.started_at)
        OR (OLD.completed_at IS NOT NULL AND NEW.completed_at IS DISTINCT FROM OLD.completed_at)
        OR (OLD.skipped_at IS NOT NULL AND NEW.skipped_at IS DISTINCT FROM OLD.skipped_at)
        OR (OLD.grant_request_id IS NOT NULL AND NEW.grant_request_id IS DISTINCT FROM OLD.grant_request_id) THEN
        RAISE EXCEPTION 'tutorial progress % % frozen columns changed', OLD.character_id, OLD.tutorial_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.version <= OLD.version THEN
        RAISE EXCEPTION 'tutorial progress % % version must rise', OLD.character_id, OLD.tutorial_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER tutorial_progress_guard BEFORE UPDATE OR DELETE ON tutorial_progress
    FOR EACH ROW EXECUTE FUNCTION shj_tutorial_progress_guard();

-- AssetOperation 加服务端内部命令 TUTORIAL_GRANT（33），两张请求结果表的 operation 取值随 proto 枚举补上；只放宽取值。
ALTER TABLE asset_requests DROP CONSTRAINT asset_requests_operation_check;
ALTER TABLE asset_requests ADD CONSTRAINT asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT', 'HOTBAR_WRITE', 'TUTORIAL_GRANT'));

ALTER TABLE account_asset_requests DROP CONSTRAINT account_asset_requests_operation_check;
ALTER TABLE account_asset_requests ADD CONSTRAINT account_asset_requests_operation_check CHECK (operation IN (
    'PICKUP', 'ITEM_MOVE', 'STACK_SPLIT', 'STACK_MERGE', 'CONTAINER_SORT', 'ITEM_LOCK', 'ITEM_UNLOCK',
    'ITEM_USE', 'ITEM_DISCARD', 'ITEM_EQUIP', 'ITEM_UNEQUIP', 'WAREHOUSE_DEPOSIT', 'WAREHOUSE_WITHDRAW',
    'SHOP_BUY', 'SHOP_BUY_UNDO', 'SHOP_SELL', 'SHOP_BUYBACK', 'TELEPORT', 'PENDING_CLAIM_TAKE',
    'QUEST_ACCEPT', 'QUEST_ABANDON', 'QUEST_SUBMIT', 'DIALOGUE_CHOOSE', 'REALM_BREAKTHROUGH',
    'MANUAL_SWITCH', 'SKILL_LOADOUT_SET', 'SETTINGS_WRITE', 'TUTORIAL_SKIP', 'GM_GRANT', 'ITEM_USE_REFUND',
    'STARTER_GRANT', 'HOTBAR_WRITE', 'TUTORIAL_GRANT'));

-- 本迁移之前建的角色不再进强制教学：每个现存角色补一行 tut_forced（quest/tutorial_flows 的强制流程 ID）
-- 已完成，时刻取迁移时刻；这些账号因此算“完成过强制教学”，之后新建的角色可一键跳过。不发放任何物品。
INSERT INTO tutorial_progress (character_id, tutorial_id, account_id, state, step, attempt, step_started_at,
    started_at, completed_at, finished_at, version, updated_at)
SELECT character_id, 'tut_forced', account_id, 'COMPLETED', 5, 1, now(), now(), now(), now(), 1, now()
FROM characters;
