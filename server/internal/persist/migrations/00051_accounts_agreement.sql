-- 账号记录接受的注册协议版本与时刻（P2-B18；README §8.17；08_operations/03 §7、CN-PRIV-003）。
-- 玩家注册在建号的同一事务里写入两列；00051 之前建的账号与机器人账号（GM 批量建号）两列为空。
-- 两列同时有值或同时为空；版本从 1 起。当前版本是否相符由服务端按配置 compliance/user_agreement 校验，不写进 CHECK。
ALTER TABLE accounts ADD COLUMN agreement_version integer CHECK (agreement_version >= 1);
ALTER TABLE accounts ADD COLUMN agreement_accepted_at timestamptz;
ALTER TABLE accounts ADD CONSTRAINT accounts_agreement_pair_ck
    CHECK ((agreement_version IS NULL) = (agreement_accepted_at IS NULL));
