-- 实例账本加“并入”步骤 MERGED_IN（ISS-277①；README §8.10.2）。
-- 新产出的数量（补偿退还）并入已有的活堆叠、不新建实例时，那一堆记一行 MERGED_IN：没有来源实例，
-- 前后位置都是这一堆所在的格，数量从原数到并入后。根事件是产出事件（退还为 compensation:<原请求>）。
-- 只放宽取值，已有行不受影响。
ALTER TABLE item_events DROP CONSTRAINT item_events_event_type_check;
ALTER TABLE item_events ADD CONSTRAINT item_events_event_type_check CHECK (event_type IN (
    'CREATED', 'MOVED', 'SPLIT', 'MERGED', 'MERGED_IN', 'BOUND', 'LOCKED', 'UNLOCKED', 'CONSUMED', 'DESTROYED'));
