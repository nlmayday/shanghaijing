-- 地面掉落（P2-B06；README §8.10.3；05_technology/02 §5；server/internal/world/loot/CONTRACT.md §5、§7）。
-- 结算事务写入 PROTECTED（有保护）或 PUBLIC（无保护）；PLANNED、CANCELLED 只在地图循环内存里。
-- 拾取、到期事务把行改成终态 PICKED、EXPIRED 并写 closed_at；终态行不再改，任何行都不删除。
-- 实例本身在 items：location = 'GROUND'、location_ref_id = drop_id。保护与到期是绝对时刻，从死亡时刻算。
-- 与草案的差别：draw_seq 用 integer（抽取序号到 300 000，smallint 装不下）；加 item_id（唯一，指向实例）、
-- roll_kind、map_instance（LiveDrops 按地图实例查，P2-S05 合同 §9）、monster_entity_id（GroundDrop.source_entity_id）、
-- created_at；索引 (map_id, state) 换成未终结行的 (map_instance)。
CREATE TABLE ground_drops (
    drop_id                bigint      PRIMARY KEY CHECK (drop_id > 0),
    death_event_id         text        NOT NULL REFERENCES kill_settlements (death_event_id) ON DELETE RESTRICT,
    draw_seq               integer     NOT NULL CHECK (draw_seq > 0),
    item_id                bigint      NOT NULL UNIQUE REFERENCES items (item_id) ON DELETE RESTRICT,
    roll_kind              text        NOT NULL CHECK (roll_kind IN ('EQUIPMENT', 'MATERIAL')),
    map_id                 text        NOT NULL CHECK (map_id <> ''),
    map_instance           text        NOT NULL CHECK (map_instance <> ''),
    pos_x_mm               integer     NOT NULL CHECK (pos_x_mm >= 0),
    pos_y_mm               integer     NOT NULL CHECK (pos_y_mm >= 0),
    state                  text        NOT NULL
        CHECK (state IN ('CREATED', 'PROTECTED', 'PUBLIC', 'PICKED', 'EXPIRED', 'CANCELLED')),
    owner_kind             text        NOT NULL CHECK (owner_kind IN ('NONE', 'CHARACTER', 'PARTY')),
    owner_character_id     bigint      NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    owner_party_id         text        NULL,
    protected_until        timestamptz NULL,
    expires_at             timestamptz NOT NULL,
    high_value             boolean     NOT NULL DEFAULT false,
    monster_entity_id      bigint      NOT NULL CHECK (monster_entity_id >= 0),
    picked_by_character_id bigint      NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    picked_request_id      text        NULL CHECK (picked_request_id <> ''),
    closed_at              timestamptz NULL,
    created_at             timestamptz NOT NULL,
    UNIQUE (death_event_id, draw_seq),
    CHECK (CASE owner_kind
        WHEN 'CHARACTER' THEN owner_character_id IS NOT NULL AND owner_party_id IS NULL
        WHEN 'PARTY' THEN owner_party_id IS NOT NULL AND owner_character_id IS NULL
        ELSE owner_character_id IS NULL AND owner_party_id IS NULL END),
    CHECK ((state IN ('PICKED', 'EXPIRED')) = (closed_at IS NOT NULL)),
    CHECK ((state = 'PICKED') = (picked_by_character_id IS NOT NULL AND picked_request_id IS NOT NULL)),
    CHECK (protected_until IS NULL OR protected_until <= expires_at),
    CHECK (state <> 'PROTECTED' OR protected_until IS NOT NULL),
    CHECK (protected_until IS NULL OR owner_kind <> 'NONE')
);
CREATE INDEX ground_drops_live_idx ON ground_drops (map_instance) WHERE state IN ('CREATED', 'PROTECTED', 'PUBLIC');
CREATE INDEX ground_drops_expiry_idx ON ground_drops (expires_at) WHERE state IN ('CREATED', 'PROTECTED', 'PUBLIC');
CREATE INDEX ground_drops_death_idx ON ground_drops (death_event_id);

-- 终态守卫：PICKED、EXPIRED、CANCELLED 的行不再改；未终结的行只能改状态与拾取、关闭列（23001）。
CREATE FUNCTION shj_ground_drops_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state IN ('PICKED', 'EXPIRED', 'CANCELLED') THEN
        RAISE EXCEPTION 'ground drop % is closed (%)', OLD.drop_id, OLD.state USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.drop_id, NEW.death_event_id, NEW.draw_seq, NEW.item_id, NEW.roll_kind, NEW.map_id, NEW.map_instance,
        NEW.pos_x_mm, NEW.pos_y_mm, NEW.owner_kind, NEW.owner_character_id, NEW.owner_party_id, NEW.protected_until,
        NEW.expires_at, NEW.high_value, NEW.monster_entity_id, NEW.created_at)
        IS DISTINCT FROM
       (OLD.drop_id, OLD.death_event_id, OLD.draw_seq, OLD.item_id, OLD.roll_kind, OLD.map_id, OLD.map_instance,
        OLD.pos_x_mm, OLD.pos_y_mm, OLD.owner_kind, OLD.owner_character_id, OLD.owner_party_id, OLD.protected_until,
        OLD.expires_at, OLD.high_value, OLD.monster_entity_id, OLD.created_at) THEN
        RAISE EXCEPTION 'ground drop %: only state and closing columns change', OLD.drop_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER ground_drops_guard BEFORE UPDATE ON ground_drops
    FOR EACH ROW EXECUTE FUNCTION shj_ground_drops_guard();
CREATE TRIGGER ground_drops_no_delete BEFORE DELETE ON ground_drops
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
