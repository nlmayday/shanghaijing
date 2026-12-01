-- 钱包（P2-S03；README §8.7；05_technology/02 §4）。余额是整数最小单位，数据库层面不为负。
-- 预留额只在地图循环内存里（05_technology/02 §1.1），不建列。一个所有者每个币种一个钱包。
CREATE TABLE wallets (
    wallet_id          bigint      PRIMARY KEY CHECK (wallet_id > 0),
    owner_character_id bigint      NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    owner_account_id   bigint      NULL REFERENCES accounts (account_id) ON DELETE RESTRICT,
    currency_id        text        NOT NULL CHECK (currency_id <> ''),
    balance            bigint      NOT NULL DEFAULT 0 CONSTRAINT wallets_balance_non_negative CHECK (balance >= 0),
    version            bigint      NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    CHECK ((owner_character_id IS NULL) <> (owner_account_id IS NULL)),
    UNIQUE (wallet_id, currency_id)
);
CREATE UNIQUE INDEX wallets_character_currency_uq ON wallets (owner_character_id, currency_id)
    WHERE owner_character_id IS NOT NULL;
CREATE UNIQUE INDEX wallets_account_currency_uq ON wallets (owner_account_id, currency_id)
    WHERE owner_account_id IS NOT NULL;
