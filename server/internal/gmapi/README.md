# server/internal/gmapi

归属：D。

GM 与运营接口、数值工作台计算接口。

| 位置 | 内容 |
|---|---|
| `calc/` | 数值工作台计算接口（P0-D15，`gm_calc.proto` 的 CalcService） |
| `world.go` | `WorldDebugger`：GM 调试命令的 world 侧接口（P1-S04，`world.Service` 实现） |
| `debug*.go` | GM 调试接口第一版（P1-D07，`gm.proto` 的 GmDebugService） |
| `grant.go` | `GrantTestItems` 的形状校验与 `ItemGranter` 接口（P2-S06；实现在 `domain/gmgrant`，由游戏服装配） |
| `testrename*.go` | 测试角色改名 RenameTestCharacters（总指挥 2026-12-08） |

## GM 调试接口（P1-D07）

- 路由 `POST /shj.v1.GmDebugService/<方法>`，请求体与响应体为 protojson；出错时 4xx/5xx 加 `ErrorReply`；`SubscribeCombatLog` 按行输出 `SubscribeCombatLogResponse`。
- 请求头：`X-Shj-Gm-Key`（内网口令，环境变量 `SHJ_GM_KEY`，至少 16 字符）、`X-Shj-Gm-Session`（GM 页面会话）、`X-Shj-Gm-Operator`（操作者）、可选 `X-Request-Id`。同一会话不能换操作者。
- 只能内网访问：装配时用 `gmapi.Listen(addr)`，地址只接受回环、RFC 1918、IPv6 ULA 与 `localhost`；`0.0.0.0`、`::`、空主机和公网地址拒绝启动（NFR-SEC-004、P1-G02）。
- 每个调试命令只转成一次 `WorldDebugger` 调用，由 world 投递到地图循环执行；gmapi 不碰世界内存。输入先按属性字典与工程安全界校验，不合格的不进 world。
- 调试解锁、切功法等状态挂在 GM 会话上：会话空闲 `SessionIdle` 后 `Sweep`（装配时 `go Run(ctx, 间隔)`）调用 world 的 `SessionEnder.EndGMSession` 清掉，有日志流的会话不过期（DEC-2026-106①）。
- 每次调用、每次会话结束写一条 `ops.action.executed`（带测试标记）。
- 每秒伤害由 gmapi 从订阅过的战斗日志计算（按 `event_id` 去重），与日志逐条相加一致；按角色查询需要 world 实现 `TargetResolver`。
- 本版没有权限分级与审批，持有口令即全部权限；正式的权限分级与审批在 P8。
- 测试物品发放 `GrantTestItems`（P2-S06）：只做形状校验（角色 ID、`request_id` ≤ 128 字符、每次 1–64 项、数量为正、模板与品阶非空），规则由资产命令 `ASSET_OPERATION_GM_GRANT` 判定。只在 dev、test 环境且 GM 调试开启时装配（与机器人建号一样，`Grants` 与 `Disabled` 同时设置拒绝启动）。`GM_NOT_TEST_ACCOUNT` 回 403，`CHARACTER_NOT_FOUND` 回 404，`TIMEOUT`、`ASSET_LOCK_TIMEOUT` 回 503。

## 测试角色改名（总指挥 2026-12-08）

- `POST /shj.v1.GmDebugService/RenameTestCharacters`，纯 JSON（不在 `gm.proto`），只在开发与测试环境装配，只在运维端口；玩家端口 404。
- 对象：`accounts.is_test = true` 账号下、名字不以 `liveops/test_character_rename.readable_prefixes` 任一前缀开头的角色（SQL 条件与代码各查一次）。只改名，不删除，不加状态。
- 新名：`name_prefix` 加 `name_suffix_chars_count` 个 `name_char_pool` 里的字，按 SHA-256(`<角色ID>:<尝试序号>`) 选字；被占用或已分给本清单前面的角色就取下一个序号；名字须过 `account/names`（不过就整次调用以该错误码失败，含数字为 2051）。跨表校验 `CFG-X-TEST-RENAME`。
- 请求 `{"execute":false}` 或空体为演练，返回清单与 `plan_hash`；`{"execute":true,"plan_hash":"<演练返回的哈希>"}` 执行，哈希与当前清单不符回 409。在线角色（Redis 租约）标 `SKIPPED_ONLINE` 跳过，执行时逐个再查一次。
- 每个角色一个事务（`accountdb.RenameTestCharacter`）：改 `characters.display_name`、删掉旧名行（旧名立即释放）、插入新名行；新名被占即整笔回滚。
- 审计：每次调用一条 `ops.action.executed`（target 写模式、确认哈希与计数，before_hash 为当前清单哈希，执行时 after_hash 为执行后清单哈希）；每改一个角色再写一条（target 写角色、账号、旧名、新名）。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
