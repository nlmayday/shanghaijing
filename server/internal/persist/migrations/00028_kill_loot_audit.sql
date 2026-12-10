-- 掉落审计（P2-B06；README §8.10.4；02_requirements/10 §13.3；CONTRACT.md §2）。
-- 一次死亡的每次抽取一行，与结算同一事务写入；按死亡事件 ID 能还原整次抽取路径。只追加。
-- roll_path 存 rules/loot.Roll 全文（含逐步的随机流与抽取值），filters 存资格规则与过滤后池哈希。
-- 与草案的差别：draw_seq 用 integer（序号到 300 000）；ground_drop_id 加外键。
CREATE TABLE kill_loot_audit (
    death_event_id         text        NOT NULL REFERENCES kill_settlements (death_event_id) ON DELETE RESTRICT,
    draw_seq               integer     NOT NULL CHECK (draw_seq > 0),
    roll_kind              text        NOT NULL CHECK (roll_kind IN ('EQUIPMENT', 'SOUL', 'MATERIAL', 'SPIRIT_STONE')),
    roll_path              jsonb       NOT NULL,
    filters                jsonb       NOT NULL,
    result_item_id         bigint      NULL REFERENCES items (item_id) ON DELETE RESTRICT,
    recipient_character_id bigint      NULL CHECK (recipient_character_id > 0),
    ground_drop_id         bigint      NULL REFERENCES ground_drops (drop_id) ON DELETE RESTRICT,
    created_at             timestamptz NOT NULL,
    PRIMARY KEY (death_event_id, draw_seq)
);

CREATE TRIGGER kill_loot_audit_append_only BEFORE UPDATE OR DELETE ON kill_loot_audit
    FOR EACH ROW EXECUTE FUNCTION shj_reject_change();
