-- 青丘驿界碑回填（P2-D05，总指挥 2026-12-30）。P2-D05 在 w01 营地补了青丘驿界碑 lm_qh_waystone，去青丘的传送路线
-- 从此要求激活它（24§6.1）。本迁移之前建的角色都出生在青丘驿营地（w01 是每个角色的出生图，00045 ①），
-- 却没有机会激活这块当时不存在的界碑；不回填的话，人在山海城或黑水泽的老角色只能徒步走回青丘。
-- 每个已有角色补一行界碑激活（waystone = true），时间取建角时间，请求号与根事件写本迁移的固定标识。
-- 已有该界碑记录的角色保留原行（ON CONFLICT DO NOTHING），可重复执行。之后建的角色在强制教学第 1 步徒步激活。
INSERT INTO landmark_discoveries (character_id, landmark_id, map_id, discovered_at, request_id, root_event_id, waystone)
SELECT character_id, 'lm_qh_waystone', 'w01', created_at,
       'migration:00055:lm_qh_waystone', 'migration:00055:lm_qh_waystone', true
FROM characters
ON CONFLICT DO NOTHING;
