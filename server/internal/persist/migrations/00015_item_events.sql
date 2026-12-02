-- 实例事件账本（P2-B01；README §8.10.2；05_technology/02 §3；02_requirements/15 §5“事件账本”）。
-- 每次创建、移动、拆分、合并、消耗、销毁一行，带请求 ID、根事件、前后位置、数量与配置哈希。只追加。
-- 同一根事件对同一实例的第 seq 步只有一行：同一事务被重放时撞唯一约束，不会记两遍。
-- 另加终态守卫（§3 不变量 2）：items 里已消耗、已销毁的行不能再 UPDATE。
CREATE TABLE item_events (
    event_id          bigint      PRIMARY KEY CHECK (event_id > 0),
    item_id           bigint      NOT NULL REFERENCES items (item_id) ON DELETE RESTRICT,
    seq               smallint    NOT NULL CHECK (seq > 0),
    event_type        text        NOT NULL CHECK (event_type IN (
        'CREATED', 'MOVED', 'SPLIT', 'MERGED', 'BOUND', 'LOCKED', 'UNLOCKED', 'CONSUMED', 'DESTROYED')),
    from_location     text        NULL CHECK (from_location IN (
        'GROUND', 'BAG', 'EQUIPPED', 'CHAR_WAREHOUSE', 'ACCOUNT_WAREHOUSE', 'MAIL_ESCROW', 'MARKET_ESCROW',
        'DIRECT_TRADE_ESCROW', 'GUILD_WAREHOUSE', 'PARTY_LOOT_ESCROW', 'NPC_BUYBACK_ESCROW', 'PENDING_CLAIM',
        'CRAFT_ESCROW', 'RISK_ESCROW', 'BREAKTHROUGH_ESCROW', 'GM_ISOLATION', 'CONSUMED', 'DESTROYED')),
    to_location       text        NOT NULL CHECK (to_location IN (
        'GROUND', 'BAG', 'EQUIPPED', 'CHAR_WAREHOUSE', 'ACCOUNT_WAREHOUSE', 'MAIL_ESCROW', 'MARKET_ESCROW',
        'DIRECT_TRADE_ESCROW', 'GUILD_WAREHOUSE', 'PARTY_LOOT_ESCROW', 'NPC_BUYBACK_ESCROW', 'PENDING_CLAIM',
        'CRAFT_ESCROW', 'RISK_ESCROW', 'BREAKTHROUGH_ESCROW', 'GM_ISOLATION', 'CONSUMED', 'DESTROYED')),
    from_container_id bigint      NULL,
    to_container_id   bigint      NULL,
    from_slot         integer     NULL,
    to_slot           integer     NULL,
    from_ref_id       bigint      NULL,
    to_ref_id         bigint      NULL,
    amount_before     bigint      NOT NULL CHECK (amount_before >= 0),
    amount_after      bigint      NOT NULL CHECK (amount_after >= 0),
    request_id        text        NOT NULL CHECK (request_id <> ''),
    root_event_id     text        NOT NULL CHECK (root_event_id <> ''),
    business_type     text        NULL,
    business_id       text        NULL,
    config_hash       text        NOT NULL CHECK (config_hash <> ''),
    created_at        timestamptz NOT NULL,
    -- 只有 CREATED 没有来处；拆分出的新堆叠记来源堆叠所在位置。
    CHECK ((event_type = 'CREATED') = (from_location IS NULL)),
    UNIQUE (root_event_id, item_id, seq)
);
CREATE INDEX item_events_item_idx ON item_events (item_id, event_id);

CREATE TRIGGER item_events_append_only BEFORE UPDATE OR DELETE ON item_events
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();

-- 终态守卫：已消耗、已销毁的实例不再变化（不移动、不穿戴、不作输入），应用层之外再挡一道。
CREATE FUNCTION shj_reject_terminal_item_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.location IN ('CONSUMED', 'DESTROYED') THEN
        RAISE EXCEPTION 'item % is terminal (%): % rejected', OLD.item_id, OLD.location, TG_OP
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER items_terminal_frozen BEFORE UPDATE ON items
    FOR EACH ROW EXECUTE FUNCTION shj_reject_terminal_item_change();
