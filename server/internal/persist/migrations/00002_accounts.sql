-- 账号（P1-B01；server/internal/persist/README.md §5.2；02_requirements/15§2.1、§15；DEC-2026-106⑤、108）。
-- 时间由应用从 platform/clock 传入，不设 DEFAULT now()。
CREATE TABLE accounts (
    account_id            bigint      PRIMARY KEY CHECK (account_id > 0),
    auth_state            text        NOT NULL DEFAULT 'UNAUTHENTICATED'
        CHECK (auth_state IN ('UNAUTHENTICATED', 'AUTHENTICATING', 'AUTHENTICATED')),
    realname_state        text        NOT NULL DEFAULT 'UNVERIFIED'
        CHECK (realname_state IN ('UNVERIFIED', 'VERIFYING', 'ADULT', 'MINOR', 'VERIFY_FAILED', 'REVIEW_REQUIRED')),
    age_band              text        NULL CHECK (age_band IS NULL),
    realname_rule_version text        NULL,
    status                text        NOT NULL DEFAULT 'NORMAL'
        CHECK (status IN ('NORMAL', 'RESTRICTED', 'FROZEN', 'BANNED')),
    restriction_scope     text[]      NOT NULL DEFAULT '{}',
    restriction_expire_at timestamptz NULL,
    session_version       bigint      NOT NULL DEFAULT 0 CHECK (session_version >= 0),
    deletion_state        text        NOT NULL DEFAULT 'NONE'
        CHECK (deletion_state IN ('NONE', 'PENDING', 'DELETED')),
    deletion_expire_at    timestamptz NULL,
    created_at            timestamptz NOT NULL,
    updated_at            timestamptz NOT NULL
);
