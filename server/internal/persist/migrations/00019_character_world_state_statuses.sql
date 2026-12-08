-- 世界态快照加状态与护盾（P2-A01、P2-A14 他方请求；README §5.6；05_technology/02§1.1“世界态”）。
-- statuses：换图保留的状态（port.Status 列表，含持续伤害的锁定部分、已跳次数、处理器实例与其导出态），
-- shields：换图保留的护盾（剩余量）。两列的到期一律是绝对 Unix 毫秒；持久层原样存取，
-- 进入世界时已过期的由世界运行时剔除。旧行取空数组，与“没有状态”同义。
ALTER TABLE character_world_state
    ADD COLUMN statuses jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(statuses) = 'array'),
    ADD COLUMN shields  jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(shields) = 'array');
