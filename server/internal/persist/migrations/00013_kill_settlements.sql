-- 击杀结算（P2-S03；README §8.9；05_technology/02 §5；02_requirements/10 §13.2、§13.3）。
-- 同一死亡事件只有一条结算：death_event_id 是主键，也是结算事务的幂等键；重放只能读到原结算。
-- 逐次抽取的掉落审计在 kill_loot_audit（B 线 P2-B06 落地）。结算行不可改写。
CREATE TABLE kill_settlements (
    death_event_id      text        PRIMARY KEY CHECK (death_event_id <> ''),
    map_id              text        NOT NULL,
    monster_template_id text        NOT NULL,
    node                smallint    NOT NULL CHECK (node >= 0),
    seed_version        text        NOT NULL,
    participants        jsonb       NOT NULL,
    qualification       jsonb       NOT NULL,
    owner_kind          text        NOT NULL CHECK (owner_kind IN ('NONE', 'CHARACTER', 'PARTY')),
    owner_character_id  bigint      NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    owner_party_id      text        NULL,
    plan_hash           text        NOT NULL CHECK (plan_hash <> ''),
    config_hash         text        NOT NULL,
    killed_at           timestamptz NOT NULL,
    committed_at        timestamptz NOT NULL,
    CHECK (CASE owner_kind
        WHEN 'CHARACTER' THEN owner_character_id IS NOT NULL AND owner_party_id IS NULL
        WHEN 'PARTY' THEN owner_party_id IS NOT NULL AND owner_character_id IS NULL
        ELSE owner_character_id IS NULL AND owner_party_id IS NULL END)
);
CREATE INDEX kill_settlements_owner_idx ON kill_settlements (owner_character_id) WHERE owner_character_id IS NOT NULL;

CREATE TRIGGER kill_settlements_append_only BEFORE UPDATE OR DELETE ON kill_settlements
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
