-- 出售给 NPC 的入账分类（P2-B11b；ISS-306①，总指挥 2026-12-14；README §8.8）。
-- 出售所得单独记 VENDOR_SALE，分录另带所售实例原来的来源分类 origin_source_class：既能单看出售变现，
-- 也能按主表把它计进该来源（如普通怪 600r）的账户。VENDOR_SALE 与 origin_source_class 互为充要；
-- VENDOR_SALE 只能是入账，或回购时对原出售分录的冲正（扣款，reverses_entry_id 非空）。
-- 只对新写入的分录生效（NOT VALID），表仍是只追加。
ALTER TABLE wallet_entries DROP CONSTRAINT wallet_entries_source_class_check;
ALTER TABLE wallet_entries
    ADD CONSTRAINT wallet_entries_source_class_check CHECK (source_class IN (
        'NATURAL', 'AUTO', 'QUEST', 'CRAFT', 'STORE', 'ACTIVITY', 'SOCIAL', 'PAYMENT', 'GM',
        'COMPENSATION', 'MIGRATION', 'TEST', 'SINK', 'VENDOR_SALE')) NOT VALID,
    ADD COLUMN origin_source_class text NULL
        CHECK (origin_source_class <> '' AND origin_source_class NOT IN ('SINK', 'VENDOR_SALE')),
    ADD CONSTRAINT wallet_entries_vendor_sale
        CHECK ((source_class = 'VENDOR_SALE') = (origin_source_class IS NOT NULL)
            AND (source_class <> 'VENDOR_SALE' OR direction = 'CREDIT' OR reverses_entry_id IS NOT NULL)) NOT VALID;
