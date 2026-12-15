-- 奖励资格与奖励暂存（P2-B14；README §8.10.14、§8.10.15；05_technology/02 §3 PENDING_CLAIM、§9 第二段、§10；
-- 02_requirements/15 §6.4、§9）。草案是两个迁移（reward_entitlements、pending_claims），合成一个文件落地。
--
-- reward_entitlements：任务等奖励先建唯一资格（同一来源同一奖励键一行），发奖事务消费它（CREATED → CONSUMED），
-- 只消费一次。本阶段没有对应系统的奖励项（本命魂、图鉴、外观、称号）记 AWAITING_SYSTEM，不丢弃，系统上线后再消费。
-- settlement_event_id 是结算事件（发放产生的实例、分录的根事件），由来源固定推出，失败重试用同一个。
-- material_chapter、material_credit_milli、material_granted：章节材料额度（25 §1）：本条计入的额度（千分之一份）
-- 与本条实际发出的整数份，同角色同章节累计，整数部分到账、余数带到下一条。
-- 守卫：不许删除；来源、奖励键、结算事件不许改；CONSUMED 行冻结；每次更新 version 上升。
CREATE TABLE reward_entitlements (
    entitlement_id        bigint      PRIMARY KEY CHECK (entitlement_id > 0),
    character_id          bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    source_type           text        NOT NULL CHECK (source_type <> ''),
    source_id             text        NOT NULL CHECK (source_id <> ''),
    reward_key            text        NOT NULL CHECK (reward_key <> ''),
    state                 text        NOT NULL CHECK (state IN ('CREATED', 'CONSUMED', 'AWAITING_SYSTEM')),
    payload               jsonb       NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    settlement_event_id   text        NOT NULL CHECK (settlement_event_id <> ''),
    material_chapter      text        NULL CHECK (material_chapter <> ''),
    material_credit_milli bigint      NOT NULL DEFAULT 0 CHECK (material_credit_milli >= 0),
    material_granted      bigint      NOT NULL DEFAULT 0 CHECK (material_granted >= 0),
    consumed_request_id   text        NULL CHECK (consumed_request_id <> '' AND length(consumed_request_id) <= 128),
    consumed_at           timestamptz NULL,
    version               bigint      NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at            timestamptz NOT NULL,
    updated_at            timestamptz NOT NULL,
    CONSTRAINT reward_entitlements_source_uq UNIQUE (character_id, source_type, source_id, reward_key),
    CHECK ((state = 'CONSUMED') = (consumed_at IS NOT NULL AND consumed_request_id IS NOT NULL)),
    CHECK (material_chapter IS NOT NULL OR (material_credit_milli = 0 AND material_granted = 0))
);
CREATE INDEX reward_entitlements_chapter_idx ON reward_entitlements (character_id, material_chapter)
    WHERE material_chapter IS NOT NULL;

CREATE FUNCTION shj_reward_entitlements_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'entitlement % cannot be deleted', OLD.entitlement_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF OLD.state = 'CONSUMED' THEN
        RAISE EXCEPTION 'entitlement % is consumed', OLD.entitlement_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.entitlement_id, NEW.character_id, NEW.source_type, NEW.source_id, NEW.reward_key, NEW.settlement_event_id,
        NEW.created_at) IS DISTINCT FROM (OLD.entitlement_id, OLD.character_id, OLD.source_type, OLD.source_id,
        OLD.reward_key, OLD.settlement_event_id, OLD.created_at) THEN
        RAISE EXCEPTION 'entitlement % frozen columns changed', OLD.entitlement_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.version <= OLD.version THEN
        RAISE EXCEPTION 'entitlement % version must rise', OLD.entitlement_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER reward_entitlements_guard BEFORE UPDATE OR DELETE ON reward_entitlements
    FOR EACH ROW EXECUTE FUNCTION shj_reward_entitlements_guard();

-- pending_claims：奖励暂存的条目（玩家侧“奖励暂存”）。条目里的实例在 items.location = 'PENDING_CLAIM'、
-- location_ref_id = pending_claim_id。seq 是本角色条目的先后（满额排队、补入按它）。暂存满额时新条目记
-- DELIVERING（服务器待投递队列，§9），腾出位置后按 seq 转 AVAILABLE；领取后 CLAIMED。灵石直接入钱包，
-- currency_id、currency_amount 本阶段不用（两者同空同有）。expires_at 是绝对到期时刻，P2 不过期为空
-- （到期以系统邮件退回在 P5，届时 → EXPIRED_TO_MAIL）。
-- 守卫：不许删除；只走 DELIVERING → AVAILABLE、AVAILABLE → CLAIMED | EXPIRED_TO_MAIL、DELIVERING → EXPIRED_TO_MAIL；
-- CLAIMED、EXPIRED_TO_MAIL 冻结；身份列不许改；每次更新 version 上升。
CREATE TABLE pending_claims (
    pending_claim_id   bigint      PRIMARY KEY CHECK (pending_claim_id > 0),
    character_id       bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    entitlement_id     bigint      NULL REFERENCES reward_entitlements (entitlement_id) ON DELETE RESTRICT,
    seq                bigint      NOT NULL CHECK (seq > 0),
    state              text        NOT NULL CHECK (state IN ('DELIVERING', 'AVAILABLE', 'CLAIMED', 'EXPIRED_TO_MAIL')),
    currency_id        text        NULL CHECK (currency_id <> ''),
    currency_amount    bigint      NULL CHECK (currency_amount >= 0),
    source_name_key    text        NOT NULL CHECK (source_name_key <> ''),
    grants             jsonb       NOT NULL CHECK (jsonb_typeof(grants) = 'array'),
    expires_at         timestamptz NULL,
    claimed_request_id text        NULL CHECK (claimed_request_id <> '' AND length(claimed_request_id) <= 128),
    claimed_at         timestamptz NULL,
    version            bigint      NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    CONSTRAINT pending_claims_seq_uq UNIQUE (character_id, seq),
    CHECK ((currency_id IS NULL) = (currency_amount IS NULL)),
    CHECK ((state = 'CLAIMED') = (claimed_at IS NOT NULL AND claimed_request_id IS NOT NULL))
);
CREATE INDEX pending_claims_open_idx ON pending_claims (character_id, seq) WHERE state IN ('DELIVERING', 'AVAILABLE');

CREATE FUNCTION shj_pending_claims_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'pending claim % cannot be deleted', OLD.pending_claim_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF OLD.state IN ('CLAIMED', 'EXPIRED_TO_MAIL') THEN
        RAISE EXCEPTION 'pending claim % is closed', OLD.pending_claim_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.state <> OLD.state AND (OLD.state, NEW.state) NOT IN (('DELIVERING', 'AVAILABLE'),
        ('AVAILABLE', 'CLAIMED'), ('AVAILABLE', 'EXPIRED_TO_MAIL'), ('DELIVERING', 'EXPIRED_TO_MAIL')) THEN
        RAISE EXCEPTION 'pending claim % % → % is not an edge', OLD.pending_claim_id, OLD.state, NEW.state
            USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.pending_claim_id, NEW.character_id, NEW.entitlement_id, NEW.seq, NEW.source_name_key, NEW.grants,
        NEW.created_at) IS DISTINCT FROM (OLD.pending_claim_id, OLD.character_id, OLD.entitlement_id, OLD.seq,
        OLD.source_name_key, OLD.grants, OLD.created_at) THEN
        RAISE EXCEPTION 'pending claim % frozen columns changed', OLD.pending_claim_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.version <= OLD.version THEN
        RAISE EXCEPTION 'pending claim % version must rise', OLD.pending_claim_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER pending_claims_guard BEFORE UPDATE OR DELETE ON pending_claims
    FOR EACH ROW EXECUTE FUNCTION shj_pending_claims_guard();

-- quest_instances.reward_snapshot（总指挥 2026-12-15 方案 b）：接取时固化的奖励包快照，只存发放的生成输入
-- （模板、数量、去向、修为与灵石数额、章节材料额度与材料、教学装备的生成参数、待系统奖励），不存算好的属性。
-- 提交时按快照发放；快照里的模板到提交时已下线，该项改发当前配置的对应项并写审计 quest.reward.version_fallback。
-- 落行的状态（ACTIVE 及以后）都必须有快照，且是 JSON 对象；快照随其他固化列一起冻结。
-- 本迁移之前已有的行取 '{}'（没有快照）：有奖励包的这类行提交时整包按当前版本发放并写同一审计。
-- 加列时的默认值只用于补齐已有行（不触发守卫），随后去掉，新行必须显式写入。
ALTER TABLE quest_instances ADD COLUMN reward_snapshot jsonb DEFAULT '{}';
ALTER TABLE quest_instances ALTER COLUMN reward_snapshot DROP DEFAULT;
ALTER TABLE quest_instances ADD CONSTRAINT quest_instances_reward_snapshot_ck
    CHECK (state IN ('HIDDEN', 'TRIGGERABLE', 'AVAILABLE')
        OR (reward_snapshot IS NOT NULL AND jsonb_typeof(reward_snapshot) = 'object'));

-- 守卫（替换 00040 的同名函数）：在原有规则上把 reward_snapshot 列入固化列。
CREATE OR REPLACE FUNCTION shj_quest_instances_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'quest instance % cannot be deleted', OLD.quest_instance_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF OLD.state IN ('COMPLETED', 'TERMINATED', 'ABANDONED', 'CLOSED_COMPENSATED') THEN
        RAISE EXCEPTION 'quest instance % is closed', OLD.quest_instance_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.quest_instance_id, NEW.character_id, NEW.quest_id, NEW.quest_type, NEW.title_key, NEW.quest_version,
        NEW.objective_version, NEW.reward_version, NEW.reward_bundle_id, NEW.attempt, NEW.accept_request_id,
        NEW.accepted_at, NEW.reward_snapshot)
        IS DISTINCT FROM
       (OLD.quest_instance_id, OLD.character_id, OLD.quest_id, OLD.quest_type, OLD.title_key, OLD.quest_version,
        OLD.objective_version, OLD.reward_version, OLD.reward_bundle_id, OLD.attempt, OLD.accept_request_id,
        OLD.accepted_at, OLD.reward_snapshot) THEN
        RAISE EXCEPTION 'quest instance % frozen columns changed', OLD.quest_instance_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.version <= OLD.version THEN
        RAISE EXCEPTION 'quest instance % version must rise', OLD.quest_instance_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
