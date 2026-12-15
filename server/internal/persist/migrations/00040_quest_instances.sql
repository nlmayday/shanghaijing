-- 任务实例（P2-B13；README §8.10.12；05_technology/02 §10；02_requirements/14 §4）。
-- 一行是一个角色对一个任务的一次接取（attempt 从 1 起，放弃后再接是新的一行，进度从零开始）。
-- HIDDEN、TRIGGERABLE、AVAILABLE 由前置图与已有实例推出，不落行；落行的只有接取之后的状态。
-- 接取时固化任务版本、目标版本、奖励版本（14 §4），以及任务类型、标题键、奖励包：配置热更不改进行中的实例。
-- 同一任务同一角色只有一个进行中的实例（部分唯一索引）；终态行（COMPLETED、TERMINATED、ABANDONED、
-- CLOSED_COMPENSATED）不再改，任何行不删除。version 每次改动加一（目标进度变化也加），世界只应用较新的任务视图。
-- 与草案的差别：加 quest_type、title_key、reward_bundle_id（固化，B14 发奖读它）、accept_request_id、
-- completable_at、closed_at、updated_at；版本三列是 text，由领域层写成“ID@内容版本”。
CREATE TABLE quest_instances (
    quest_instance_id bigint      PRIMARY KEY CHECK (quest_instance_id > 0),
    character_id      bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    quest_id          text        NOT NULL CHECK (quest_id <> ''),
    quest_type        text        NOT NULL CHECK (quest_type <> ''),
    title_key         text        NOT NULL CHECK (title_key <> ''),
    state             text        NOT NULL CHECK (state IN ('HIDDEN', 'TRIGGERABLE', 'AVAILABLE', 'ACTIVE', 'COMPLETABLE',
        'REWARDING', 'COMPLETED', 'FAILED', 'TERMINATED', 'ABANDONED', 'MIGRATION_REQUIRED', 'CLOSED_COMPENSATED')),
    quest_version     text        NOT NULL CHECK (quest_version <> ''),
    objective_version text        NOT NULL CHECK (objective_version <> ''),
    reward_version    text        NOT NULL CHECK (reward_version <> ''),
    reward_bundle_id  text        NULL CHECK (reward_bundle_id <> ''),
    attempt           smallint    NOT NULL CHECK (attempt >= 1),
    accept_request_id text        NOT NULL CHECK (accept_request_id <> '' AND length(accept_request_id) <= 128),
    accepted_at       timestamptz NOT NULL,
    completable_at    timestamptz NULL,
    completed_at      timestamptz NULL,
    closed_at         timestamptz NULL,
    version           bigint      NOT NULL DEFAULT 1 CHECK (version >= 1),
    updated_at        timestamptz NOT NULL,
    CONSTRAINT quest_instances_attempt_uq UNIQUE (character_id, quest_id, attempt),
    CHECK ((state = 'COMPLETED') = (completed_at IS NOT NULL)),
    CHECK ((state IN ('ABANDONED', 'FAILED', 'TERMINATED', 'CLOSED_COMPENSATED')) = (closed_at IS NOT NULL))
);
-- 同一任务同一角色只有一个进行中的实例（并发接取只有一个成功）。
CREATE UNIQUE INDEX quest_instances_live_uq ON quest_instances (character_id, quest_id)
    WHERE state IN ('ACTIVE', 'COMPLETABLE', 'REWARDING', 'MIGRATION_REQUIRED');
CREATE INDEX quest_instances_character_idx ON quest_instances (character_id, quest_id);

-- 守卫：终态行不再改，任何行不删除（23001）。
CREATE FUNCTION shj_quest_instances_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'quest instance % cannot be deleted', OLD.quest_instance_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF OLD.state IN ('COMPLETED', 'TERMINATED', 'ABANDONED', 'CLOSED_COMPENSATED') THEN
        RAISE EXCEPTION 'quest instance % is closed', OLD.quest_instance_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.quest_instance_id, NEW.character_id, NEW.quest_id, NEW.quest_type, NEW.title_key, NEW.quest_version,
        NEW.objective_version, NEW.reward_version, NEW.reward_bundle_id, NEW.attempt, NEW.accept_request_id,
        NEW.accepted_at)
        IS DISTINCT FROM
       (OLD.quest_instance_id, OLD.character_id, OLD.quest_id, OLD.quest_type, OLD.title_key, OLD.quest_version,
        OLD.objective_version, OLD.reward_version, OLD.reward_bundle_id, OLD.attempt, OLD.accept_request_id,
        OLD.accepted_at) THEN
        RAISE EXCEPTION 'quest instance % frozen columns changed', OLD.quest_instance_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.version <= OLD.version THEN
        RAISE EXCEPTION 'quest instance % version must rise', OLD.quest_instance_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER quest_instances_guard BEFORE UPDATE OR DELETE ON quest_instances
    FOR EACH ROW EXECUTE FUNCTION shj_quest_instances_guard();
