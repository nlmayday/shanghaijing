-- 测试账号获得的一切物品带测试标记（ISS-407，总指挥 2026-12-31，红线类；AGENTS.md §4“GM 和测试产生的资产带测试标记”）。
-- 原来 items.test_marked 由来源分类推出（00010：source_class IN ('GM','TEST')），测试账号打怪、做任务、买东西得到的实例
-- 来源是 NATURAL、QUEST、STORE，不带标记。把来源标成 TEST 会丢掉原来的来源分类，所以测试标记改为独立的存储列：
-- ① test_marked 去掉生成表达式，变成普通列（已有的值保留），默认 false；
-- ② 触发器守住两条：GM、TEST 来源总是带标记；标记只能加、不能去（任何 UPDATE 把 true 改回 false 都被拒绝）；
-- ③ 账本 item_events 加步骤 TEST_MARKED：只记“这一行加上了测试标记”，前后位置都是实例当前所在，数量不变；
-- ④ 回填：现在归测试账号（accounts.is_test）持有的活实例（角色名下或账号仓库，非 CONSUMED、DESTROYED）中未带标记的，
--    逐件先记一行 TEST_MARKED（请求号、根事件、配置哈希写 migration:ISS-407，业务类型 MIGRATION、业务号 ISS-407），
--    再只改 test_marked 这一个字段（不动版本、位置、更新时间）。已带标记的不再选中，所以可以重复执行。
-- 账本行 ID 按 platform/id 的 Snowflake 格式取（毫秒自 2026-01-01 UTC，节点号 1023 留给迁移，序号按行），时间晚于此前
-- 所有账本行，早于此后所有运行时账本行，账本“最后一行即当前位置”的对账照常成立。
-- 之后的新实例由资产内核在创建与换所有者处统一打标记（asset/instance markForOwner），测试账号击杀的掉落在击杀结算时打标记。
ALTER TABLE items ALTER COLUMN test_marked DROP EXPRESSION IF EXISTS;
ALTER TABLE items ALTER COLUMN test_marked SET DEFAULT false;
UPDATE items SET test_marked = false WHERE test_marked IS NULL;
ALTER TABLE items ALTER COLUMN test_marked SET NOT NULL;

CREATE OR REPLACE FUNCTION shj_items_test_mark() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.test_marked := coalesce(NEW.test_marked, false) OR NEW.source_class IN ('GM', 'TEST');
    IF TG_OP = 'UPDATE' AND OLD.test_marked AND NOT NEW.test_marked THEN
        RAISE EXCEPTION 'item %: test mark cannot be cleared', OLD.item_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE TRIGGER items_test_mark_only_adds BEFORE INSERT OR UPDATE ON items
    FOR EACH ROW EXECUTE FUNCTION shj_items_test_mark();

ALTER TABLE item_events DROP CONSTRAINT IF EXISTS item_events_event_type_check;
ALTER TABLE item_events ADD CONSTRAINT item_events_event_type_check CHECK (event_type IN (
    'CREATED', 'MOVED', 'SPLIT', 'MERGED', 'MERGED_IN', 'BOUND', 'LOCKED', 'UNLOCKED', 'CONSUMED', 'DESTROYED',
    'TEST_MARKED'));

WITH candidates AS (
    SELECT i.item_id, i.location, i.container_id, i.slot, i.location_ref_id, i.amount,
           row_number() OVER (ORDER BY i.item_id) - 1 AS n
    FROM items i
    LEFT JOIN characters c ON c.character_id = i.owner_character_id
    JOIN accounts a ON a.account_id = coalesce(i.owner_account_id, c.account_id)
    WHERE a.is_test AND NOT i.test_marked AND i.location NOT IN ('CONSUMED', 'DESTROYED')
), clock AS (
    SELECT (extract(epoch FROM clock_timestamp()) * 1000)::bigint - 1767225600000 AS ms, clock_timestamp() AS at
)
INSERT INTO item_events (event_id, item_id, seq, event_type, from_location, to_location, from_container_id,
    to_container_id, from_slot, to_slot, from_ref_id, to_ref_id, amount_before, amount_after, request_id,
    root_event_id, business_type, business_id, config_hash, created_at)
SELECT ((clock.ms + k.n / 4096) << 22) | (1023 << 12) | (k.n % 4096), k.item_id,
       1 + coalesce((SELECT max(e.seq) FROM item_events e
                     WHERE e.item_id = k.item_id AND e.root_event_id = 'migration:ISS-407'), 0),
       'TEST_MARKED', k.location, k.location, k.container_id, k.container_id, k.slot, k.slot,
       k.location_ref_id, k.location_ref_id, k.amount, k.amount, 'migration:ISS-407', 'migration:ISS-407',
       'MIGRATION', 'ISS-407', 'migration:ISS-407', clock.at
FROM candidates k CROSS JOIN clock;

UPDATE items i SET test_marked = true
FROM accounts a
WHERE a.account_id = coalesce(i.owner_account_id,
                              (SELECT c.account_id FROM characters c WHERE c.character_id = i.owner_character_id))
  AND a.is_test AND NOT i.test_marked AND i.location NOT IN ('CONSUMED', 'DESTROYED');
