-- 突破消耗修为写扣减分录（P2-B09b；ISS-308②，总指挥 2026-12-15；README §8.10.6）。
-- 突破在同一事务里写一条负数分录：business_type = 'BREAKTHROUGH'、business_id = 突破命令的 request_id、
-- leg = 'char:<id>:breakthrough'、source_class = 'SINK'（与钱包分录的去向分类同名）、base_amount = 0，
-- after = before + amount。负数与 SINK 互为充要，SINK 只用于 BREAKTHROUGH；入账分录照旧为正。
-- 表里已有的行都是正数入账，约束直接校验。表仍是只追加。
ALTER TABLE cultivation_entries DROP CONSTRAINT cultivation_entries_amount_check;
ALTER TABLE cultivation_entries DROP CONSTRAINT cultivation_entries_source_class_check;
ALTER TABLE cultivation_entries
    ADD CONSTRAINT cultivation_entries_amount_check CHECK (amount <> 0),
    ADD CONSTRAINT cultivation_entries_source_class_check CHECK (source_class IN ('NATURAL', 'AUTO', 'QUEST',
        'CRAFT', 'STORE', 'ACTIVITY', 'SOCIAL', 'PAYMENT', 'GM', 'COMPENSATION', 'MIGRATION', 'TEST', 'SINK')),
    ADD CONSTRAINT cultivation_entries_spend CHECK ((amount < 0) = (source_class = 'SINK')
        AND (amount > 0 OR (business_type = 'BREAKTHROUGH' AND base_amount = 0 AND after = before + amount)));
