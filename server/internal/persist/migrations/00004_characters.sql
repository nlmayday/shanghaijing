-- 角色（P1-B01；README §5.4；15§3.1、§3.3）。槽位上限等玩法数值从配置读，不写进 CHECK。
CREATE TABLE characters (
    character_id        bigint      PRIMARY KEY CHECK (character_id > 0),
    account_id          bigint      NOT NULL REFERENCES accounts (account_id) ON DELETE RESTRICT,
    slot                smallint    NOT NULL CHECK (slot >= 0),
    class_id            text        NOT NULL,
    display_name        text        NOT NULL,
    appearance          jsonb       NOT NULL,
    lifecycle           text        NOT NULL DEFAULT 'ACTIVE'
        CHECK (lifecycle IN ('ACTIVE', 'PENDING_DELETE', 'PURGED')),
    delete_requested_at timestamptz NULL,
    purge_at            timestamptz NULL CHECK (lifecycle <> 'PENDING_DELETE' OR purge_at IS NOT NULL),
    create_request_id   text        NOT NULL,
    last_login_at       timestamptz NULL,
    created_at          timestamptz NOT NULL,
    updated_at          timestamptz NOT NULL,
    UNIQUE (account_id, create_request_id)
);
CREATE UNIQUE INDEX characters_active_slot_uq ON characters (account_id, slot) WHERE lifecycle = 'ACTIVE';
CREATE INDEX characters_account_idx ON characters (account_id);
