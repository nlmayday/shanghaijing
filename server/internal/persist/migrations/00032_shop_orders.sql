-- NPC 商店订单（P2-B10；README §8.10.8；02_requirements/24 §8.1、§9；05_technology/02 §8）。
-- 一条购买命令一行，与扣款、交付、限购计数同一事务写入；(character_id, request_id) 唯一，同一请求只成交一次。
-- 误购撤销把 COMPLETED 改成 UNDONE 并写撤销请求号与时刻，一条订单只撤销一次；UNDONE 的行不再改，任何行都不删除。
-- undo_until 是撤销截止的绝对时刻（提交时刻加 npc_service 的撤销窗口）。
-- 与草案的差别：单价、总价允许 0（npc/offers.base_price 最小 0，0 价不写钱包分录）；加 item_amounts（交付时各实例的数量，
-- 撤销时核对未使用、未拆分）、merged（并入已有堆叠的订单不支持快捷撤销）、wallet_entry_id（撤销冲正的原分录）、
-- period_start（限购与库存计数所在周期，撤销时退回同一周期）、undone_at。
CREATE TABLE shop_orders (
    order_id        bigint      PRIMARY KEY CHECK (order_id > 0),
    character_id    bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    request_id      text        NOT NULL CHECK (request_id <> '' AND length(request_id) <= 128),
    shop_id         text        NOT NULL CHECK (shop_id <> ''),
    offer_id        text        NOT NULL CHECK (offer_id <> ''),
    offer_version   bigint      NOT NULL CHECK (offer_version > 0),
    unit_price      bigint      NOT NULL CHECK (unit_price >= 0),
    quantity        bigint      NOT NULL CHECK (quantity > 0),
    total_price     bigint      NOT NULL CHECK (total_price >= 0),
    currency_id     text        NOT NULL CHECK (currency_id <> ''),
    state           text        NOT NULL CHECK (state IN ('COMPLETED', 'UNDONE')),
    undo_until      timestamptz NOT NULL,
    undo_request_id text        NULL CHECK (undo_request_id <> '' AND length(undo_request_id) <= 128),
    item_ids        bigint[]    NOT NULL,
    item_amounts    bigint[]    NOT NULL,
    merged          boolean     NOT NULL,
    wallet_entry_id bigint      NULL REFERENCES wallet_entries (entry_id) ON DELETE RESTRICT,
    period_start    timestamptz NOT NULL,
    committed_at    timestamptz NOT NULL,
    undone_at       timestamptz NULL,
    CONSTRAINT shop_orders_request_uq UNIQUE (character_id, request_id),
    CONSTRAINT shop_orders_undo_uq UNIQUE (character_id, undo_request_id),
    CHECK (total_price = unit_price * quantity),
    CHECK ((state = 'UNDONE') = (undo_request_id IS NOT NULL)),
    CHECK ((state = 'UNDONE') = (undone_at IS NOT NULL)),
    CHECK (cardinality(item_ids) = cardinality(item_amounts)),
    CHECK (merged OR cardinality(item_ids) > 0)
);
CREATE INDEX shop_orders_recent_idx ON shop_orders (character_id, undo_until) WHERE state = 'COMPLETED';

-- 守卫：UNDONE 的行不再改；COMPLETED 的行只能改成 UNDONE（只改状态与撤销列）（23001）。
CREATE FUNCTION shj_shop_orders_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state = 'UNDONE' THEN
        RAISE EXCEPTION 'shop order % is undone', OLD.order_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.order_id, NEW.character_id, NEW.request_id, NEW.shop_id, NEW.offer_id, NEW.offer_version, NEW.unit_price,
        NEW.quantity, NEW.total_price, NEW.currency_id, NEW.undo_until, NEW.item_ids, NEW.item_amounts, NEW.merged,
        NEW.wallet_entry_id, NEW.period_start, NEW.committed_at)
        IS DISTINCT FROM
       (OLD.order_id, OLD.character_id, OLD.request_id, OLD.shop_id, OLD.offer_id, OLD.offer_version, OLD.unit_price,
        OLD.quantity, OLD.total_price, OLD.currency_id, OLD.undo_until, OLD.item_ids, OLD.item_amounts, OLD.merged,
        OLD.wallet_entry_id, OLD.period_start, OLD.committed_at) THEN
        RAISE EXCEPTION 'shop order %: only the undo columns change', OLD.order_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER shop_orders_guard BEFORE UPDATE ON shop_orders
    FOR EACH ROW EXECUTE FUNCTION shj_shop_orders_guard();
CREATE TRIGGER shop_orders_no_delete BEFORE DELETE ON shop_orders
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
