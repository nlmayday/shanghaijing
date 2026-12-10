-- 装备出售负债（ISS-292，总指挥 2026-12-10；P2-B06）。
-- 生成时由 rules 算出（02_requirements/24 §7.1，rules/econ.VendorPrice），随实例存下；出售（P2-B11）按存下的值结清、
-- 不重算。已有行（GM 测试发放等）为 0。
ALTER TABLE equipment_instances
    ADD COLUMN vendor_liability bigint NOT NULL DEFAULT 0 CHECK (vendor_liability >= 0);
