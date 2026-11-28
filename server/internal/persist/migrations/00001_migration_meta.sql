-- 迁移框架自己的元数据表（server/internal/persist/README.md §1）。P0 不建业务表。
CREATE TABLE schema_migrations (
    version     integer     PRIMARY KEY,
    name        text        NOT NULL UNIQUE,
    sha256      char(64)    NOT NULL,
    applied_at  timestamptz NOT NULL DEFAULT now()
);
