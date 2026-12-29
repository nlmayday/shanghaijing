-- 物品获得时间（P2-S07i；前端 P2-C02“新获得”角标，总指挥 2026-12-26：不做服务端已读状态）。
-- 实例进入本人持有（背包、穿戴、角色仓库、账号仓库）的绝对时刻，取资产命令的时钟时间（platform 时钟），
-- 与位置、所有者在同一条 UPDATE、同一个资产事务里写入（asset/instance.AcquiredAfter）。
-- 回填：00054 之前的行一律为空，表示“未知、不算新”（ItemInstanceView.acquired_at_unix_ms = 0）。
-- 不用 created_at 或 updated_at 回填：created_at 是地面掉落或托管生成的时刻，updated_at 是最后一次移动或加锁，
-- 两者都不是进入持有的时刻；空值诚实，且不会让上线时所有旧物品都显示“新获得”。地面、托管与从未进入持有的行也为空。
ALTER TABLE items ADD COLUMN acquired_at timestamptz NULL;
