-- 修为分录（README §8.10.6；草案归 P2-B09，P2-B06 先落地：击杀结算写修为分录）。
-- 每笔修为一行，与业务变更同一事务；同一业务同一腿只有一行（击杀结算 business_type = 'KILL_SETTLEMENT'、
-- business_id = 死亡事件 ID、leg = 'char:<id>:kill'）。before/after 是当前节点内修为。只追加。
CREATE TABLE cultivation_entries (
    entry_id       bigint      PRIMARY KEY CHECK (entry_id > 0),
    character_id   bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    amount         bigint      NOT NULL CHECK (amount > 0),
    base_amount    bigint      NOT NULL CHECK (base_amount >= 0),
    multipliers    jsonb       NOT NULL CHECK (jsonb_typeof(multipliers) = 'object'),
    budget_account text        NULL CHECK (budget_account <> ''),
    before         bigint      NOT NULL CHECK (before >= 0),
    after          bigint      NOT NULL CHECK (after >= 0),
    node_before    smallint    NOT NULL CHECK (node_before >= 1),
    node_after     smallint    NOT NULL CHECK (node_after >= 1),
    business_type  text        NOT NULL CHECK (business_type <> ''),
    business_id    text        NOT NULL CHECK (business_id <> ''),
    leg            text        NOT NULL CHECK (leg <> ''),
    source_class   text        NOT NULL CHECK (source_class IN ('NATURAL', 'AUTO', 'QUEST', 'CRAFT', 'STORE',
        'ACTIVITY', 'SOCIAL', 'PAYMENT', 'GM', 'COMPENSATION', 'MIGRATION', 'TEST')),
    request_id     text        NOT NULL CHECK (request_id <> ''),
    root_event_id  text        NOT NULL CHECK (root_event_id <> ''),
    config_hash    text        NOT NULL CHECK (config_hash <> ''),
    created_at     timestamptz NOT NULL,
    UNIQUE (business_type, business_id, leg)
);
CREATE INDEX cultivation_entries_character_idx ON cultivation_entries (character_id, entry_id);

CREATE TRIGGER cultivation_entries_append_only BEFORE UPDATE OR DELETE ON cultivation_entries
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
