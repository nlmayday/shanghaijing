-- 教学门派武器落地拾取（ISS-331，总指挥 2026-12-25；02_requirements/14 §7.2 第三行“拾取……背包满时直入教学暂存”；
-- 05_technology/02 §5.1：PICKED 为“实例转入一个合法位置”，不新增状态）。
-- 地面掉落多一种来源：source_kind = 'TUTORIAL'。它不来自击杀：没有死亡事件与抽取序号，改挂发放它的教学奖励资格
-- （entitlement_id）；只归一个角色，整个地面存续期受保护（protected_until = expires_at），从不转 PUBLIC。
-- 到期不销毁：到期事务以本人名义提交一次拾取（背包，背包满进奖励暂存），行照常写 PICKED。
-- 已有行与击杀结算写入的行取默认值 KILL。新列与原有不可改列一起冻结。
ALTER TABLE ground_drops ADD COLUMN source_kind text NOT NULL DEFAULT 'KILL' CHECK (source_kind IN ('KILL', 'TUTORIAL'));
ALTER TABLE ground_drops ADD COLUMN entitlement_id bigint NULL REFERENCES reward_entitlements (entitlement_id) ON DELETE RESTRICT;
ALTER TABLE ground_drops ALTER COLUMN death_event_id DROP NOT NULL;
ALTER TABLE ground_drops ALTER COLUMN draw_seq DROP NOT NULL;
ALTER TABLE ground_drops ADD CONSTRAINT ground_drops_source_shape CHECK (CASE source_kind
    WHEN 'KILL' THEN death_event_id IS NOT NULL AND draw_seq IS NOT NULL AND entitlement_id IS NULL
    ELSE death_event_id IS NULL AND draw_seq IS NULL AND entitlement_id IS NOT NULL
        AND owner_kind = 'CHARACTER' AND protected_until = expires_at END);
CREATE INDEX ground_drops_tutorial_idx ON ground_drops (owner_character_id)
    WHERE source_kind = 'TUTORIAL' AND state IN ('CREATED', 'PROTECTED', 'PUBLIC');

-- 守卫（替换 00027 的同名函数）：不可改列加上 source_kind、entitlement_id。
CREATE OR REPLACE FUNCTION shj_ground_drops_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state IN ('PICKED', 'EXPIRED', 'CANCELLED') THEN
        RAISE EXCEPTION 'ground drop % is closed (%)', OLD.drop_id, OLD.state USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.drop_id, NEW.source_kind, NEW.death_event_id, NEW.draw_seq, NEW.entitlement_id, NEW.item_id, NEW.roll_kind,
        NEW.map_id, NEW.map_instance, NEW.pos_x_mm, NEW.pos_y_mm, NEW.owner_kind, NEW.owner_character_id,
        NEW.owner_party_id, NEW.protected_until, NEW.expires_at, NEW.high_value, NEW.monster_entity_id, NEW.created_at)
        IS DISTINCT FROM
       (OLD.drop_id, OLD.source_kind, OLD.death_event_id, OLD.draw_seq, OLD.entitlement_id, OLD.item_id, OLD.roll_kind,
        OLD.map_id, OLD.map_instance, OLD.pos_x_mm, OLD.pos_y_mm, OLD.owner_kind, OLD.owner_character_id,
        OLD.owner_party_id, OLD.protected_until, OLD.expires_at, OLD.high_value, OLD.monster_entity_id, OLD.created_at) THEN
        RAISE EXCEPTION 'ground drop %: only state and closing columns change', OLD.drop_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;
