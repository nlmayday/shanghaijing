# data/schema

归属：D。

配置 Schema，与 `data/config` 同样按配置域分目录。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

## 阶段范围清单 `_common/stage_scope.yaml`（P1-D06）

受版本控制，列出本阶段已启用的门派、地图、怪物、技能和资源。数量类校验（CFG-CHK-002、005、009）、资源校验（CFG-CHK-011）和 CFG-X-STAGE-SCOPE、CFG-X-MAP-BAKE 按它运行；清单外的对象在报告里显示“尚无数据”，不算通过，整行结果显示“范围内通过”。`shj-cfg check -scope none` 可不带清单运行（只给测试用）。

维护规则：

- 启用新的地图、怪物、技能、门派或资源，在启用它们的同一个提交里改这份清单；校验器会拒绝清单里有、配置里没有的对象。
- 地图条目的 `navmesh_version` 与 `bake_content_hash`（`make maps` 打印的 content_hash）成对固定。改动地图几何（阻挡、安全区、点位等）会使哈希变化，必须在同一个提交里把地图源文件的 `navmesh_version` 加一、`world/maps` 的同名字段跟着改，并更新这里的版本与哈希；否则 CFG-X-MAP-BAKE 拒绝。
- 试验场场地（地图源 `map_type: TEST_RANGE`，`data/maps/README.md`§2.8）不写进 `maps`，写进 `range_maps`：同一写法、同样成对固定，CFG-X-MAP-BAKE 对它跑全部烘焙规则；`range_maps` 只收 `TEST_RANGE` 地图，`maps` 不收。
- 进入新阶段时，把 `stage` 改成新阶段，并按该阶段的范围增删条目。
