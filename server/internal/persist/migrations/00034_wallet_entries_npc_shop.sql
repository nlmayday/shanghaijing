-- NPC 商店购买的去向子类与它的冲正（P2-B10b；ISS-300①，总指挥 2026-12-14；README §8.8）。
-- 购买扣款记 SINK / NPC_SHOP，不与 NPC 服务费 SERVICE_FEE 混用。误购撤销是原分录的冲正：同一分类与子类，
-- 方向相反（入账），reverses_entry_id 引用原扣款，不算新产出。SINK 入账只允许是冲正。
-- 只对新写入的分录生效（NOT VALID），表仍是只追加。
ALTER TABLE wallet_entries DROP CONSTRAINT wallet_entries_sink_subclass_check;
ALTER TABLE wallet_entries DROP CONSTRAINT wallet_entries_sink;
ALTER TABLE wallet_entries
    ADD CONSTRAINT wallet_entries_sink_subclass_check
        CHECK (sink_subclass IN ('SERVICE_FEE', 'NPC_SHOP')) NOT VALID,
    ADD CONSTRAINT wallet_entries_sink
        CHECK ((source_class = 'SINK') = (sink_subclass IS NOT NULL)
            AND (source_class <> 'SINK' OR direction = 'DEBIT' OR reverses_entry_id IS NOT NULL)) NOT VALID;
