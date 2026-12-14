-- NPC 商店限购与库存计数（P2-B10；README §8.10.9；02_requirements/24 §9）。
-- 一个限购维度、一个所有者、一件商品、一个周期一行；周期起点是业务日（或业务周）05:00，跨重置点自然落到新行，
-- 所以维护跨越重置点也只重置一次。计数与到账同一事务改，误购撤销退回原周期。上限从配置读，不进 CHECK。
-- reset_at 是下一次重置的绝对时刻；不重置（永久限购、永久库存）为 NULL。
-- 与草案的差别：scope 加 STOCK（全服按商品计的库存，owner_id 固定 0）；reset_at 可空（不重置）；加 updated_at。
CREATE TABLE shop_purchase_counters (
    scope        text        NOT NULL CHECK (scope IN ('CHARACTER', 'ACCOUNT', 'STOCK')),
    owner_id     bigint      NOT NULL CHECK (owner_id >= 0),
    offer_id     text        NOT NULL CHECK (offer_id <> ''),
    period_start timestamptz NOT NULL,
    purchased    bigint      NOT NULL CHECK (purchased >= 0),
    reset_at     timestamptz NULL CHECK (reset_at > period_start),
    version      bigint      NOT NULL DEFAULT 0 CHECK (version >= 0),
    updated_at   timestamptz NOT NULL,
    PRIMARY KEY (scope, owner_id, offer_id, period_start),
    CHECK ((scope = 'STOCK') = (owner_id = 0))
);
