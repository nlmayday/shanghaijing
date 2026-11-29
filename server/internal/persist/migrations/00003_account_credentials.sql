-- 账号认证方式（P1-B01；README §5.3；15§2.1“可更换的认证方式”）。secret_hash 为 Argon2id PHC 串，不存明文。
CREATE TABLE account_credentials (
    credential_id bigint      PRIMARY KEY CHECK (credential_id > 0),
    account_id    bigint      NOT NULL REFERENCES accounts (account_id) ON DELETE RESTRICT,
    method        text        NOT NULL CHECK (method IN ('PASSWORD')),
    identifier    text        NOT NULL,
    secret_hash   text        NULL CHECK (method <> 'PASSWORD' OR secret_hash IS NOT NULL),
    created_at    timestamptz NOT NULL,
    updated_at    timestamptz NOT NULL,
    revoked_at    timestamptz NULL,
    UNIQUE (method, identifier)
);
CREATE INDEX account_credentials_account_idx ON account_credentials (account_id);
