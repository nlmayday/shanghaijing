-- 部署冒烟的 P2 检查（deploy/smoke.sh 读它；放在 server/ 里让测试缓存跟踪它；只读）：列出缺失的表、列、约束，一个都不缺时输出 none。
-- 只查系统目录，不读写业务数据。写成单条 SELECT，不含单引号（字符串用美元引号），
-- 好让 smoke.sh 去掉注释行后整段放进 psql -c。persist 包的测试在迁移后的临时 schema 上
-- 跑同一个文件，保证这里的名字与迁移一致。
SELECT coalesce(string_agg(missing, $q$ $q$ ORDER BY missing), $q$none$q$) FROM (
    SELECT $q$column:accounts.is_test$q$ AS missing
    WHERE NOT EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = $q$accounts$q$ AND column_name = $q$is_test$q$)
    UNION ALL
    SELECT $q$table:$q$ || t FROM unnest(ARRAY[$q$asset_requests$q$, $q$containers$q$, $q$items$q$, $q$wallets$q$,
        $q$wallet_entries$q$, $q$kill_settlements$q$, $q$equipment_instances$q$, $q$item_events$q$]) AS t
    WHERE to_regclass(t) IS NULL
    UNION ALL
    SELECT $q$constraint:$q$ || c FROM unnest(ARRAY[$q$asset_requests_pkey$q$, $q$kill_settlements_pkey$q$,
        $q$wallet_entries_leg_uq$q$, $q$wallets_balance_non_negative$q$, $q$items_one_location$q$,
        $q$items_single_piece$q$]) AS c
    WHERE NOT EXISTS (SELECT 1 FROM pg_constraint
        WHERE conname = c AND connamespace = current_schema()::regnamespace)
) AS m
