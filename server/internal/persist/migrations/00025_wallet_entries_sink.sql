-- 账本的去向分类（P2-B12；ISS-280③，总指挥 2026-12-09；README §8.8）。
-- 消耗类分录的分类是 SINK（06_data/03 §2 只列来源分类），并带子类 sink_subclass；
-- 现有子类 SERVICE_FEE（NPC 服务费：区域传送费，以后的 NPC 服务费）。
-- SINK 只能是扣款，必须带子类；子类只属于 SINK。只对新写入的分录生效（NOT VALID），表仍是只追加。
ALTER TABLE wallet_entries DROP CONSTRAINT wallet_entries_source_class_check;
ALTER TABLE wallet_entries
    ADD CONSTRAINT wallet_entries_source_class_check CHECK (source_class IN (
        'NATURAL', 'AUTO', 'QUEST', 'CRAFT', 'STORE', 'ACTIVITY', 'SOCIAL', 'PAYMENT', 'GM',
        'COMPENSATION', 'MIGRATION', 'TEST', 'SINK')),
    ADD COLUMN sink_subclass text NULL CHECK (sink_subclass IN ('SERVICE_FEE')),
    ADD CONSTRAINT wallet_entries_sink
        CHECK ((source_class = 'SINK') = (sink_subclass IS NOT NULL)
            AND (source_class <> 'SINK' OR direction = 'DEBIT')) NOT VALID;
