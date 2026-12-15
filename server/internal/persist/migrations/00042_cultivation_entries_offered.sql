-- 修为分录记实际到账量并带封顶前应得量（P2-B09c；ISS-308 追加裁决，总指挥 2026-12-15；README §8.10.6）。
-- 入账分录的 amount 是实际进入角色的量：边界节点、最后节点封顶截掉的部分不记进 amount；
-- offered_amount 记封顶前本来应得的量，供主表产出预算与封顶浪费统计（offered_amount − amount = 截掉的量）。
-- 入账分录 offered_amount > 0 且 >= amount，整笔被截掉时 amount = 0（只有这时 amount 可为 0）；
-- 负数分录（突破扣减 SINK、门槛重结算截断 ADJUST）不经封顶，offered_amount = amount，
-- 全表 sum(offered_amount − amount) 就是入账时的封顶浪费。
-- 门槛重结算（总指挥 2026-12-15 a)）：门槛调低后重结算落在边界或最后节点被截，差额写一条负数分录：
-- business_type = 'THRESHOLD_RESETTLE'、source_class = 'ADJUST'、base_amount = 0、after = before + amount。
-- 历史行（总指挥 2026-12-15 b)）：本迁移之前写入的行不改 amount，标 legacy = true，不参与对账恒等式校验；
-- 回填 offered_amount = amount。回填时临时停用只追加触发器，只写新列，写完即恢复；之后表仍是只追加。
ALTER TABLE cultivation_entries
    ADD COLUMN offered_amount bigint NULL,
    ADD COLUMN legacy boolean NOT NULL DEFAULT false;

ALTER TABLE cultivation_entries DISABLE TRIGGER cultivation_entries_append_only;
UPDATE cultivation_entries SET offered_amount = amount, legacy = true;
ALTER TABLE cultivation_entries ENABLE TRIGGER cultivation_entries_append_only;

ALTER TABLE cultivation_entries ALTER COLUMN offered_amount SET NOT NULL;
-- amount <> 0 改由 offered 约束保证（0 只许整笔被截掉的入账）；00038 的 spend 约束改写：
-- 负数与 SINK、ADJUST 互为充要，SINK 只属于 BREAKTHROUGH，ADJUST 只属于 THRESHOLD_RESETTLE。
ALTER TABLE cultivation_entries DROP CONSTRAINT cultivation_entries_amount_check;
ALTER TABLE cultivation_entries DROP CONSTRAINT cultivation_entries_spend;
ALTER TABLE cultivation_entries DROP CONSTRAINT cultivation_entries_source_class_check;
ALTER TABLE cultivation_entries
    ADD CONSTRAINT cultivation_entries_source_class_check CHECK (source_class IN ('NATURAL', 'AUTO', 'QUEST',
        'CRAFT', 'STORE', 'ACTIVITY', 'SOCIAL', 'PAYMENT', 'GM', 'COMPENSATION', 'MIGRATION', 'TEST', 'SINK', 'ADJUST')),
    ADD CONSTRAINT cultivation_entries_spend CHECK ((amount < 0) = (source_class IN ('SINK', 'ADJUST'))
        AND (amount >= 0 OR (base_amount = 0 AND after = before + amount
            AND CASE source_class WHEN 'SINK' THEN business_type = 'BREAKTHROUGH'
                ELSE business_type = 'THRESHOLD_RESETTLE' END))),
    ADD CONSTRAINT cultivation_entries_offered CHECK (CASE WHEN amount < 0 THEN offered_amount = amount
        ELSE offered_amount > 0 AND offered_amount >= amount END);
