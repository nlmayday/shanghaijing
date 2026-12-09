-- 实例账本加原因列 reason（ISS-275① 补充；README §8.10.2）。
-- 扣了归营符但人没到达营地时退还 1 张，退还的账本行（CREATED 或 MERGED_IN）写原因短名：
-- DEATH、LEFT_MAP、CAMP_UNAVAILABLE、RELOCATE_FAILED（协议 RefundReason 去掉前缀）。
-- 其他账本行没有原因，为 NULL；已有行不受影响。取值由应用层校验，这里只挡空串。
ALTER TABLE item_events ADD COLUMN reason text NULL CHECK (reason <> '');
