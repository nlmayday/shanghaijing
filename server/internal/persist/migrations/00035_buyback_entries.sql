-- NPC 回购条目（P2-B11；README §8.10.10；02_requirements/24 §8.2；05_technology/02 §8；DEC-2026-155）。
-- 出售事务对每件出售的实例写一行 BUYBACK_AVAILABLE（SOLD_TO_NPC 只是出售事务内的瞬间态），实例在
-- items：location = 'NPC_BUYBACK_ESCROW'、location_ref_id = buyback_entry_id。回购事务改成 BOUGHT_BACK；
-- 到期清理与超上限挤掉（先进先出）改成 EXPIRED_SALVAGED，close_reason 分别为 EXPIRED、EVICTED，实例此时才销毁。
-- 终态行不再改，任何行都不删除。expires_at 是回购到期的绝对时刻（出售提交时刻加 24 小时，配置 buyback.ttl_ms）。
-- (character_id, sale_request_id, item_id) 唯一：同一出售事务重试只产生一条回购记录。
-- 与草案的差别：price 允许 0（教学装出售价值为 0，可 0 价回购，不写钱包分录）；加 liability_settled（出售结清的
-- 装备出售负债，06_data/03 §6）、sale_wallet_entry_id（回购时冲正的出售入账分录，0 价为空）、
-- buyback_request_id（回购命令的请求号）。
CREATE TABLE buyback_entries (
    buyback_entry_id     bigint      PRIMARY KEY CHECK (buyback_entry_id > 0),
    character_id         bigint      NOT NULL REFERENCES characters (character_id) ON DELETE RESTRICT,
    item_id              bigint      NOT NULL REFERENCES items (item_id) ON DELETE RESTRICT,
    fifo_seq             bigint      NOT NULL CHECK (fifo_seq > 0),
    state                text        NOT NULL CHECK (state IN ('BUYBACK_AVAILABLE', 'BOUGHT_BACK', 'EXPIRED_SALVAGED')),
    close_reason         text        NULL CHECK (close_reason IN ('BOUGHT_BACK', 'EXPIRED', 'EVICTED')),
    price                bigint      NOT NULL CHECK (price >= 0),
    liability_settled    bigint      NOT NULL CHECK (liability_settled >= 0),
    currency_id          text        NOT NULL CHECK (currency_id <> ''),
    sale_request_id      text        NOT NULL CHECK (sale_request_id <> '' AND length(sale_request_id) <= 128),
    sale_wallet_entry_id bigint      NULL REFERENCES wallet_entries (entry_id) ON DELETE RESTRICT,
    buyback_request_id   text        NULL CHECK (buyback_request_id <> '' AND length(buyback_request_id) <= 128),
    sold_at              timestamptz NOT NULL,
    expires_at           timestamptz NOT NULL,
    closed_at            timestamptz NULL,
    CONSTRAINT buyback_entries_fifo_uq UNIQUE (character_id, fifo_seq),
    CONSTRAINT buyback_entries_sale_uq UNIQUE (character_id, sale_request_id, item_id),
    CHECK (expires_at > sold_at),
    CHECK ((state = 'BUYBACK_AVAILABLE') = (close_reason IS NULL)),
    CHECK ((state = 'BUYBACK_AVAILABLE') = (closed_at IS NULL)),
    CHECK ((state = 'BOUGHT_BACK') = (close_reason IS NOT DISTINCT FROM 'BOUGHT_BACK')),
    CHECK ((state = 'BOUGHT_BACK') = (buyback_request_id IS NOT NULL)),
    CHECK ((price = 0) = (sale_wallet_entry_id IS NULL))
);
-- 一个实例同时只在一条可回购的条目里。
CREATE UNIQUE INDEX buyback_entries_item_live_uq ON buyback_entries (item_id) WHERE state = 'BUYBACK_AVAILABLE';
-- 回购列表与先进先出挤掉按角色、序号取；到期清理按到期时刻取。
CREATE INDEX buyback_entries_live_idx ON buyback_entries (character_id, fifo_seq) WHERE state = 'BUYBACK_AVAILABLE';
CREATE INDEX buyback_entries_due_idx ON buyback_entries (expires_at) WHERE state = 'BUYBACK_AVAILABLE';

-- 守卫：终态行不再改；BUYBACK_AVAILABLE 的行只能改成终态（只改状态与关闭列）（23001）。
CREATE FUNCTION shj_buyback_entries_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state <> 'BUYBACK_AVAILABLE' THEN
        RAISE EXCEPTION 'buyback entry % is closed', OLD.buyback_entry_id USING ERRCODE = 'restrict_violation';
    END IF;
    IF (NEW.buyback_entry_id, NEW.character_id, NEW.item_id, NEW.fifo_seq, NEW.price, NEW.liability_settled,
        NEW.currency_id, NEW.sale_request_id, NEW.sale_wallet_entry_id, NEW.sold_at, NEW.expires_at)
        IS DISTINCT FROM
       (OLD.buyback_entry_id, OLD.character_id, OLD.item_id, OLD.fifo_seq, OLD.price, OLD.liability_settled,
        OLD.currency_id, OLD.sale_request_id, OLD.sale_wallet_entry_id, OLD.sold_at, OLD.expires_at) THEN
        RAISE EXCEPTION 'buyback entry %: only the closing columns change', OLD.buyback_entry_id
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER buyback_entries_guard BEFORE UPDATE ON buyback_entries
    FOR EACH ROW EXECUTE FUNCTION shj_buyback_entries_guard();
CREATE TRIGGER buyback_entries_no_delete BEFORE DELETE ON buyback_entries
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
