-- 钱包分录（P2-S03；README §8.8；05_technology/02 §4）。不可变：只追加，冲正用新分录引用原分录。
-- 同一 business_type + business_id + leg 唯一；变动前后余额都不为负且与金额、方向一致。
-- request_id：客户端命令为其 request_id，服务端发起的事务（击杀结算等）为其幂等键。
CREATE TABLE wallet_entries (
    entry_id          bigint      PRIMARY KEY CHECK (entry_id > 0),
    wallet_id         bigint      NOT NULL,
    currency_id       text        NOT NULL,
    direction         text        NOT NULL CHECK (direction IN ('CREDIT', 'DEBIT')),
    amount            bigint      NOT NULL CHECK (amount > 0),
    balance_before    bigint      NOT NULL CHECK (balance_before >= 0),
    balance_after     bigint      NOT NULL CHECK (balance_after >= 0),
    business_type     text        NOT NULL CHECK (business_type <> ''),
    business_id       text        NOT NULL CHECK (business_id <> ''),
    leg               text        NOT NULL CHECK (leg <> ''),
    counterparty      text        NULL,
    source_class      text        NOT NULL CHECK (source_class IN (
        'NATURAL', 'AUTO', 'QUEST', 'CRAFT', 'STORE', 'ACTIVITY', 'SOCIAL', 'PAYMENT', 'GM',
        'COMPENSATION', 'MIGRATION', 'TEST')),
    request_id        text        NOT NULL CHECK (request_id <> ''),
    root_event_id     text        NOT NULL CHECK (root_event_id <> ''),
    reverses_entry_id bigint      NULL REFERENCES wallet_entries (entry_id) ON DELETE RESTRICT,
    config_hash       text        NOT NULL,
    created_at        timestamptz NOT NULL,
    CHECK (balance_after = balance_before + CASE direction WHEN 'CREDIT' THEN amount ELSE -amount END),
    FOREIGN KEY (wallet_id, currency_id) REFERENCES wallets (wallet_id, currency_id) ON DELETE RESTRICT,
    CONSTRAINT wallet_entries_leg_uq UNIQUE (business_type, business_id, leg)
);
CREATE INDEX wallet_entries_wallet_idx ON wallet_entries (wallet_id, entry_id);
-- 一条分录最多被冲正一次。
CREATE UNIQUE INDEX wallet_entries_reversal_uq ON wallet_entries (reverses_entry_id)
    WHERE reverses_entry_id IS NOT NULL;

CREATE TRIGGER wallet_entries_append_only BEFORE UPDATE OR DELETE ON wallet_entries
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
