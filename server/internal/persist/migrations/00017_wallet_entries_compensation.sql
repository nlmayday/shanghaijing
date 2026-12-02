-- 补偿分录的工单号与审计记录（P2-B03；README §8.8；DEC-2026-166；05_technology/02 §14）。
-- GM 向正式账号补发只走 COMPENSATION 来源，必须带工单号与审计记录引用，缺任一由数据库拒绝。
-- 只对新写入的分录生效（NOT VALID）：已有分录不改写，表仍是只追加。
ALTER TABLE wallet_entries
    ADD COLUMN ticket_id text NULL,
    ADD COLUMN audit_ref text NULL,
    ADD CONSTRAINT wallet_entries_compensation_audit
        CHECK (source_class <> 'COMPENSATION' OR (coalesce(ticket_id, '') <> '' AND coalesce(audit_ref, '') <> '')) NOT VALID;
