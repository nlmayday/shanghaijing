-- 普通地标发现（P2-S07e；README §8.14；ISS-333②）：landmark_discoveries 同时记界碑激活与普通地标发现。
-- waystone 区分两者：true 是界碑激活（开通传送；本迁移之前写入的行全是界碑，默认值即回填），false 是普通地标发现
-- （只供探索类任务目标与预填，不开通传送，不计入城中药铺档位）。传送与药铺的读取只取 waystone = true。
ALTER TABLE landmark_discoveries ADD COLUMN waystone boolean NOT NULL DEFAULT true;
