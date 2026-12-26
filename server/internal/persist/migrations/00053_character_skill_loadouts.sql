-- 角色的功法与技能装配（P2-A09；README §8.10.7；02_requirements/04 §2.2、06 §11）。
-- 一个角色一行；没有行等于门派的第一条功法、技能栏从未设置、从未切换过功法。第一次换装配或切换功法时建行。
-- skill_bar 按槽位顺序存技能 ID，空槽为空串（与 SkillLoadoutSet、SelfState.equipped_skill_ids 同形，末尾空槽不存）；
-- 槽数、解锁与跨功法规则由服务端按配置校验，不写进 CHECK。
-- 功法切换记录（06 §11）：trial_used 首次试修已用；free_switch_realm 已用掉“突破后第一次免费”的大境界（空串为没有）；
-- switch_cooldown_until 是冷却到期的绝对时刻（不存剩余秒数），从未切换为 NULL。
-- 切换的扣费（wallet_entries，SINK / MANUAL_SWITCH）、功法、冷却与免费次数在同一个资产事务里提交。
-- 守卫：不许删除；角色不许改；每次更新 version 上升。违反一律 restrict_violation。
CREATE TABLE character_skill_loadouts (
    character_id          bigint      PRIMARY KEY REFERENCES characters (character_id) ON DELETE RESTRICT,
    manual_id             text        NOT NULL CHECK (manual_id <> ''),
    skill_bar             text[]      NOT NULL DEFAULT '{}',
    trial_used            boolean     NOT NULL DEFAULT false,
    free_switch_realm     text        NOT NULL DEFAULT '',
    switch_cooldown_until timestamptz NULL,
    version               bigint      NOT NULL CHECK (version >= 1),
    updated_at            timestamptz NOT NULL,
    CONSTRAINT character_skill_loadouts_bar_ck CHECK (
        array_ndims(skill_bar) IS NULL OR (array_ndims(skill_bar) = 1 AND array_position(skill_bar, NULL) IS NULL))
);

CREATE FUNCTION shj_character_skill_loadouts_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'loadout of % cannot be deleted', OLD.character_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.character_id IS DISTINCT FROM OLD.character_id THEN
        RAISE EXCEPTION 'loadout of % moved', OLD.character_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.version <= OLD.version THEN
        RAISE EXCEPTION 'loadout of % version must rise', OLD.character_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER character_skill_loadouts_guard BEFORE UPDATE OR DELETE ON character_skill_loadouts
    FOR EACH ROW EXECUTE FUNCTION shj_character_skill_loadouts_guard();

-- 功法切换费的去向子类 MANUAL_SWITCH（不与 NPC 服务费 SERVICE_FEE、商店 NPC_SHOP 混用）。只对新写入的分录生效。
ALTER TABLE wallet_entries DROP CONSTRAINT wallet_entries_sink_subclass_check;
ALTER TABLE wallet_entries
    ADD CONSTRAINT wallet_entries_sink_subclass_check
        CHECK (sink_subclass IN ('SERVICE_FEE', 'NPC_SHOP', 'MANUAL_SWITCH')) NOT VALID;
