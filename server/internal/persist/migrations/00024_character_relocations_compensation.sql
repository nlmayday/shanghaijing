-- 位置事务的补偿标记与作废记录（P2-B12；ISS-273③；README §8.13）。
-- compensation：世界的反向位置事务（port.Relocation.Compensation），参与幂等比较，不收费。
-- voided：作废记录。补偿事务提交时原正向请求还没有记录，就在同一事务里给原 request_id 记一行 voided=true
-- （原请求号 = 补偿请求号去掉 ':rollback'），原正向事务之后到达时命中这一行被拒绝，不写位置。
-- 作废行的 from/to 取补偿事务的对调，落点为 0，first_arrival 为 false。两类不能同时成立。
ALTER TABLE character_relocations
    ADD COLUMN compensation boolean NOT NULL DEFAULT false,
    ADD COLUMN voided       boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT character_relocations_void_ck CHECK (NOT (compensation AND voided));
