# P1 阶段门禁报告（初稿：G01～G04）

初稿日期 2026-12-01；data-check 与测试编号两项已按 DEC-2026-153 复核更新（§2.2、§4.1、§4.2、§8）。初稿只执行与报告：不改代码、配置或数据，没有为了让门禁通过动任何东西；做不到、没做、测不了的项照实标出，结论不勾门禁复选框（P1/README.md“阶段门禁”四项保持未勾）。

结论用语：**通过**（有证据）、**未通过**（跑了且失败）、**延后**（有决策号，不阻塞）、**待测**（需要别人或别的环境、别的任务先完成）。判定口径读 `docs/tasks/P1/README.md`“阶段门禁”“试玩清单”“合同变更”，以及 DEC-2026-104、105、139、142、146、147、151、152（决策台账 `00_governance/03`，只引编号与要点，不抄正文）。

## 0. 复现

```sh
git switch --detach f00d698                  # 本报告基线（origin/main 当时的最新提交）
make design-link && pnpm install --frozen-lockfile && make gen
make check
make data-check
SHJ_DEV_HOST=<开发机地址> make test          # 含连开发机 PostgreSQL、Redis 的集成测试
```

| 项 | 值 |
|---|---|
| 基线 | origin/main `f00d698`（`feat(world): 怪物追击分散站位`），工作树干净 |
| 配置版本 / 哈希 | `dev-5ff16fb5985e` / `5ff16fb5985e`（`make data-check` 输出） |
| 部署版本 | 开发机最新部署 build `f00d698`（主持人提供的冒烟结果，见 G02） |
| 机器 | 本机 Apple 芯片、12 核，期间另有 agent 与会话并行，耗时与基准只作参考 |
| 没做的事 | 没跑 `make deploy`、`make e2e`，没有 ssh；没有 source `.env`；没有改任何配置与数值 |

## 1. 结论一览

| 门禁 | 子项 | 结论 | 一句话 |
|---|---|---|---|
| G01 | `make check` | **通过** | 13 步全绿；包体积在预算内；基准回退一步仍因无基线跳过（ISS-170） |
| G01 | `make data-check` | **通过（复核 2026-12-01）** | 阻塞 0 条（初稿 29 条）；DEC-2026-153①②处理后：怪物三技能补预警，CFG-X-SKILL-TELEGRAPH 对未上线门派技能降为警告（21 条，照列），CFG-CHK-011 改核对表现键清单；CFG-CHK-001/009/019/025 满足本项文字要求，见 §2.2 |
| G01 | 集成测试连开发机 | **通过（清理待核）** | `SHJ_DEV_HOST=<开发机地址> make test` 通过；`make check` 走离线模式不含此项；临时 schema 与键前缀已删的现场核对待主持人 |
| G02 | 部署与可达性 | **通过（附两项延后）** | 冒烟 9 项全过；手机浏览器进入世界按 DEC-2026-146 移到 P9；“开发机以外的电脑”见 §3 |
| G03 | 非法移动与频率限制 | **通过（复核 2026-12-01）** | 行为测试齐全且通过；SEC-001、002、004、005、007 的测试已改名带编号（DEC-2026-153④，只改名不改断言），与 SEC-003 一起测试名都带编号，见 §4.1 |
| G03 | 战斗运行时与 TC-* | **通过（复核 2026-12-01）** | TC-DMG-001、PEN-001、CRIT-001 在运行时路径各有带编号的测试；TC-DOT-001、CAP-003/004 的运行时测试已改名带编号，见 §4.2 |
| G03 | 七个无编号需求的行为测试清单 | **通过（列出）** | 清单见 §4.4；FR-CBT-003 的“预警命中识别率”类验收在追踪矩阵里仍标“待补” |
| G03 | e2e 试玩清单 | **待测** | P1-C14 未做完，归前端会话；本报告只记录现状 |
| G03 | CBT-B05 | **待 A21、D18** | A21 进行中、D18 未开始 |
| G03 | CBT-B03 | **有报告，口径待裁决** | `gate-CBT-B03.md`：按字面全部合法空间，八功法资质 1.30 起越过硬上限；常规范围内通过；ISS-158 待裁决，P1-D23 在做拟定 |
| G03 | G2 周期与凡品魂维修 | **通过** | G2 P50/P90 32.64 / 58.18（线 33 / 66），见 `proposal-d20.md`；全量 7 分 4 秒（`perf-d21.md`） |
| G03 | 5v5 | **延后（只记录）** | 随 P1-D18、ISS-131 |
| G04 | `BenchmarkZoneTick` | **本机通过，开发机实测延后** | 本机约 1.1 毫秒/tick、P99 约 1.7 毫秒（线 15）；开发机 10 分钟无积压与 P99 延后到大版本，与 100 人压测同批（DEC-2026-152，总指挥 2026-12-01），不阻塞 |
| G04 | 100 人压测 | **延后** | DEC-2026-152①，大版本再做，不阻塞 |
| G04 | 安全三项 | **测试齐全，抓包实测待主持人** | 密码不明文、Origin 白名单、超大帧断开都有测试且通过；“抓包确认”未做 |

## 2. P1-G01 全量检查

### 2.1 `make check`

命令：`make check`（基线 `f00d698`，`pnpm install --frozen-lockfile` 后）。结果：末行“make check: 全部通过”。

| 步骤 | 结果 | 用时 | 说明 |
|---|---|---|---|
| check-fmt / check-vet / check-staticcheck | 通过 | 2 / 13 / 38 秒 | gofmt、go vet、staticcheck 无告警 |
| check-guard | 通过 | 14 秒 | 公开仓库检查（design/、art/、密钥、内网地址） |
| check-imports / check-forbid | 通过 | 各 1 秒 | 导入方向、禁用调用（`time.Now`、`math/rand`） |
| check-scripts | 通过 | 53 秒 | 脚本测试 |
| check-go-test | 通过 | 651 秒 | `go test -race`，**离线模式**（`test-offline`：连开发机的集成测试跳过，见 §2.3） |
| check-go-norace | 通过 | 349 秒 | 非 race 大样本 |
| check-cover | 通过 | — | `rules` 各包覆盖率见下 |
| check-ts | 通过 | 313 秒 | 类型检查与 vitest |
| check-size | 通过 | 3 秒 | 包体积预算，见下 |
| check-bench | **跳过** | — | 没有 `tools/bench/baseline-darwin-arm64.txt`；基线要在开发机空闲时生成，ISS-170、DEC-2026-142②，未获授权上开发机，P1-D13 该子项未勾 |

覆盖率（`shj-check cover -min 80`）：attr 89.7、combat 90.4、skill 90.3、item 84.7、soul 86.3、loot 89.4、realm 84.9、econ 84.2、forge 85.0、pk 89.9；build 100、num 97.7、contract 100、geom 100、matrix 85.3；timeline 89.3。全部不低于 80%。

包体积（gzip 后，`web/budget.config.json`）：

| 类别 | 实测 | 上限 | 说明 |
|---|---|---|---|
| 首屏（`index.html`） | 58.9 KB | 120 KB | 目标 80 KB 以内（总指挥口径），余量 21 KB |
| 登录前必下（pre-login） | 66.1 KB | 80 KB | |
| 世界模块 | 259.8 KB | 350 KB | 含 PixiJS，余量 90.2 KB |
| 面板（最大 Hud.tsx） | 9.6 KB | 40 KB | |
| session 层 | 7.2 KB | 7.7 KB | 余量 0.5 KB，接近上限，P2 加账号功能前要留意 |

### 2.2 `make data-check`

命令：`make data-check`（先跑过 `make assets` 补资源清单，结果不变）。退出码非零，“结果：有阻塞级失败”。

| 子项 | 结果 | 证据 |
|---|---|---|
| CFG-CHK-001 对新增数据仍通过 | 通过（范围内） | “范围内通过”；告警只剩 2 条“目标域尚无数据”：`social/vein_tax_rules`（P6）、`pk/extraction_rules`（P4）。P0 的 4 条里 `pk/respawn_rules` 与 `world/regions` 已清零，符合 DEC-2026-104④ 的分阶段安排 |
| CFG-CHK-019 从“尚无数据”变为通过 | 通过 | “anti_cheat_rules 至少两档速度窗口，auto_punish=false 通过” |
| CFG-CHK-025 从“尚无数据”变为通过 | 通过 | “刷新池有 budget_id 且不随人数缩放…通过” |
| CFG-CHK-009 对本阶段地图引用通过 | 通过（范围内） | “范围内通过”；黑水、赤岩、赤岩深处、昆仑四区无地图，属五区八洞天全量检查留后的部分 |
| CFG-CHK-011 对本阶段资源引用通过 | **通过（复核）** | 初稿阻塞 5 条、告警 18 条，原因是预警与表现键 `fx_*` 由客户端表现注册表绘制、不在资源清单里，清单与校验口径不一致。DEC-2026-153②改口径：`fx_` 键不进资源清单，改核对表现键清单 `data/schema/_common/fx_keys.yaml`，每个键必须登记，未登记即阻塞，清单缺失按错误处理（不是不查）；清单与客户端表现注册表（各门派 `index.ts`、`default-fx.ts` 的预警条目、`fx-config.json` 的默认命中键）的一致性由 `formal.TestFxKeysMatchClientRegistry` 核对。复核结果：阶段范围内行用到的 `fx_` 键全部已登记（配置里目前只有剑修与怪物技能用 `fx_` 键），阻塞 0、告警 0；非 `fx_` 的资源引用仍照旧核对资源清单 |
| 附加项 CFG-X-SKILL-TELEGRAPH（DEC-2026-145、153①） | **通过（复核）** | 怪物 `n01_bite`、`n01_punch`、`n02_venom` 已补 `telegraph_asset: fx_telegraph_circle`（SINGLE 取目标脚下标记圈，ISS-160），阻塞 0。“已上线”以阶段范围清单 `data/schema/_common/stage_scope.yaml` 的 `skills` 为数据依据：清单内的技能（剑修八个与怪物三个）有问题仍阻塞；清单外的体修、丹修、御兽、兽魂技能降为警告，**21 条照列、不静默**（`zyw_a1`、`zyw_j1`、`zyw_j2`、`zyw_x2`、`bcd_a1`、`bcd_a2`、`bcd_a3`、`bcd_d1`、`bcd_d2`、`bcd_h1`、`bcd_h2`、`wly_a1`、`wly_a2`、`wly_q1`、`wly_q2`、`wly_f1`、`soul_qiongqi`、`soul_taotie`、`soul_jiuwei`、`soul_kuiniu`、`soul_xuanwu`），各门派随 P2 任务进范围清单后升回阻塞；没有范围清单时全部阻塞 |
| CFG-CHK-013 | 告警 1 | 开发快照无 `release.yaml`，最迟首次发布前清零（DEC-2026-104④，P8） |
| CFG-X-SKILL-BUDGET | 告警 6 | 技能行缺位移、控制、治疗占比字段（ISS-105），同 P0 |

结论（2026-12-01 复核，DEC-2026-153①②）：**通过**。`make data-check` 阻塞 0，退出码 0；告警 31 条：CFG-X-SKILL-TELEGRAPH 21（未上线门派，见上）、CFG-X-SKILL-BUDGET 6（ISS-105）、CFG-CHK-005 3（`loot_profile_p1_none` 占位，DEC-2026-135，P2 填掉落）、CFG-CHK-013 1（无 `release.yaml`，P8 前清零）；另有 2 条“目标域尚无数据”的提示（`social/vein_tax_rules`、`pk/extraction_rules`）。初稿的修改由 D 线完成，配置版本哈希随之改变。

遗留：21 条门派技能的 `telegraph_asset` 随 P2-F02～F04 补齐并进范围清单，升回阻塞（见 §6.1 第 8 项）。`make data-check` 从本次起是完整 `make check` 的一步，`make check-quick` 在 `data/` 有改动时也会跑（DEC-2026-153③，合同变更见 `P1/README.md`）。

### 2.3 集成测试连开发机

`make check` 的 Go 测试走 `test-offline`，连开发机的集成测试被跳过（persisttest 会打印跳过原因），因此 `make check` 全绿**不覆盖**这一项。单独跑：

```sh
SHJ_DEV_HOST=<开发机地址> make test
```

结果：通过。`make test` 的 `go test -race -count=1 -timeout 20m ./...`与随后的 `pnpm -r run test` 都完成，最后一行为 `tools/placeholder test: Done`，该目标没有出现失败行。注意：本次只保留了输出的最后几行，逐包通过清单与“跑完后临时 schema 与键前缀已删除”的现场核对（连开发机查库里是否残留 `persisttest` 临时 schema 与键前缀）没有做，列入主持人复核；`persisttest` 的清理由其自身测试保证。

## 3. P1-G02 部署到开发机

| 子项 | 结论 | 证据 |
|---|---|---|
| `make deploy` 完成；迁移已执行；健康接口返回构建版本与配置哈希 | 通过 | 主持人提供：最新部署 build `f00d698` 冒烟 9 项全过。9 项见 `deploy/smoke.sh`：健康接口（构建号与配置哈希，且不带出主机地址）、登录页可取、WebSocket 握手 101、https 健康接口、wss 握手 101、玩家端口取不到循环指标（404，DEC-2026-151②）、运维端口循环指标无口令 401、GM 等端口从开发机以外不可达（逐端口）。迁移步骤在冒烟之前，失败则不切版本（`deploy_test.sh` 核对步骤顺序，P1-D12） |
| 开发机以外的一台电脑能打开登录页并进入世界（wss） | 通过（无头浏览器） | P1-D12 交付说明：开发机以外的电脑用无头 Chrome 走通注册、建角、进入世界、移动；https/wss 由内网 CA 方案提供（DEC-2026-138，https 端口），P1 试玩仍走 http/ws（玩家端口），不要求设备装根证书 |
| 一部手机的浏览器进入世界 | **延后** | DEC-2026-146：手机适配移到 P9。D12 当时用 844×390 触屏模拟进入过世界，不作为手机验收 |
| GM 试验场只能从内网访问 | 通过 | 冒烟“GM 端口外部不可达”；GM 经运维端口的内网入口转发，容器入口脚本取私有地址监听，`gmapi.Listen` 不接受 0.0.0.0（`cmd/shj-gameserver/settings_test.go` 覆盖 NFR-SEC-004 的最小要求） |

遗留（来自 D12 交付说明，已核对状态）：真机手机 P9；“后进入的玩家看不见先在线的玩家”已由 `scene.Join` 经 `aoi.Admit` 当场算视野修复（`world.TestJoinView…`、`aoi.TestAdmitBetweenUpdates`，A.md 交付说明）；开发机世界时钟漂移已修（DEC-2026-142③，`zone/clock_test.go`），**部署后在开发机复测偏差**一项未见记录，列入待办。

## 4. P1-G03 验收用例逐条对上

测试名按“包.测试”写，路径相对 `server/internal/`。以下测试全部在 §2.1 的 `make check` 中通过；连开发机的几个只在 §2.3 里运行。

### 4.1 非法移动与频率限制（SEC-*）

门禁要求“测试名里带编号”。初稿时只有 SEC-003 的测试名带编号；DEC-2026-153④（门禁文字不放宽）之后，SEC-001、002、004、005、007 的行为测试已改名，在函数名末尾带编号（Go 函数名不能有连字符，写作 `SEC001`，沿用 `TestYujianDashSEC003` 的写法），只改名，断言与逻辑不动。下表“测试”列是改名后的名字，`go test -run SEC00` 能一次选中它们。

| 编号 | 内容 | 测试 | 名字带编号 |
|---|---|---|---|
| SEC-001 | 超速、攒包大位移、坐标跳变 | `world/move.TestGuardSegmentOverBalanceRejectedSEC001`、`TestGuardHeldPacketsSEC001`、`TestGuardJumpSEC001`；`world/scene.TestSceneRejectsJumpSEC001`；`cmd/shj-bot.TestIllegalMovementSuite`（子用例名“SEC-001 over speed / burst displacement / coordinate jump”） | 是（已改名） |
| SEC-002 | 穿墙、穿角、沿阻挡边走 | `world/move.TestGuardThroughWallBlockedSEC002`、`TestGuardCornerCutBlockedSEC002`、`TestGuardAlongBlockerEdgeSEC002`；shj-bot 子用例“SEC-002 through wall / across corner” | 是（已改名） |
| SEC-003 | 位移技能不穿墙、终点不可站立时失败且无位移 | `content/skill/qingming.TestYujianDashSEC003`；`world/scene.TestDashMovesBeforeSelecting`、`TestContextDisplace`；`world/combat/combattest.TestTerrainBlocksDisplacement`（DEC-2026-141② 重述） | 是 |
| SEC-004 | 弱网（300 毫秒、8% 丢包）非 `LAG` 拒绝为 0 | `world/move.TestGuardLagSEC004`；`world/scene.TestWeakNetworkTenMinutesSEC004`（假时钟 10 分钟）；`cmd/shj-bot.TestWeakNetworkSuiteSEC004`（连开发机） | 是（已改名） |
| SEC-005 | 频率限制：移动意图、普攻与技能提交两类 | `gateway.TestMoveOverLimitDroppedSEC005`、`TestCastOverLimitRejectedSEC005`、`TestRateViolationWindowSignalsAndDisconnectsSEC005`、`TestTotalRateDisconnectsSEC005`；`cmd/shj-bot.TestOverrateSuiteSEC005`（连开发机，断言丢弃或拒绝并最终断开） | 是（已改名） |
| SEC-007 | 每段叠加余量只算一次 | `world/move.TestBudgetSlackCountedOnceSEC007`；shj-bot 子用例“SEC-007 slack per segment” | 是（已改名） |

SEC-006 不在本阶段门禁范围。SEC-005 其余命令类留到后续阶段（P1/README“阶段门禁”原文）。

### 4.2 战斗运行时与 TC-*

| 编号 | 运行时路径测试 | 名字带编号 |
|---|---|---|
| TC-DMG-001 | `world/combat/resolve.TestResolveTCDMG001`（普通 106、暴击 159） | 是 |
| TC-PEN-001 | `world/combat/resolve.TestResolveTCPEN001` | 是 |
| TC-CRIT-001 | `world/combat/resolve.TestResolveTCCRIT001` | 是 |
| TC-DOT-001（青冥剑阵提前离开只吃到对应跳数，2.5 秒离开吃 2 跳） | `content/skill/qingming.TestQingmingFieldTicksTCDOT001`（已改名） | 是（已改名） |
| TC-CAP-003、TC-CAP-004（冷却与普攻间隔底线） | `world/combat/cast.TestCooldownAtCommitWithFloorsTCCAP003TCCAP004`（已改名）；公式层 `rules/skill.TestFinalCooldownTCCAP003`、`TestBasicIntervalTCCAP004`（P0 G03） | 是（运行时已改名）；是（公式层） |

“结果与 P0 公式库逐项相同”：`resolve` 包的三个测试以 P0 同一组输入调用运行时结算，断言与 `rules/combat` 一致；结算明细可由 `Reconstruct` 逐步还原（P1-A20，`rules/combat.TestHitTermsRestoreFinal`）。

### 4.3 追踪矩阵里无编号用例的七个需求：行为测试清单

按 A、B 线任务“测试先行”落地的测试，门禁时列名。

| 需求 | 行为 | 测试 |
|---|---|---|
| FR-ACC-001 注册 | 只存 Argon2id 哈希；同密码哈希不同；字段校验；重名；日志无密码并发事件；创建角色与归一化名唯一 | `account.TestRegisterStoresOnlyArgon2idHash`、`TestSamePasswordHashesDiffer`、`TestVerifyUsesParametersInHash`、`TestRegisterFieldValidation`、`TestRegisterDuplicateName`、`TestRegisterLogsNoPasswordAndEmitsEvent`、`TestCredentialRules`；`persist` 迁移与归一化名并发唯一（P1-B01 测试，集成） |
| FR-ACC-002 登录与会话 | 登录返回会话；失败不可区分；账号、设备、IP 限流（ACCOUNT-AUTH-RATE-V1）；冻结独立错误码；Redis 不可用时失败关闭；顶号与重连 | `account.TestLoginReturnsSession`、`TestLoginFailuresAreIndistinguishable`、`TestLoginRateVerdicts`、`TestLoginFrozenAccount`、`TestLoginFailsClosedWithoutRedis`、`TestLoginRehashesOldParameters`、`TestHashConcurrencyLimit`、`TestConfirmTakeoverRevokesOldSession`、`TestConcurrentTakeoverOnlyOneWins`、`TestTakeoverTokenExpires`；`gateway.TestLoginWhileOnlineRequiresTakeover`、`TestTakeoverEndsOldConnection`、`TestReconnectReplacesLiveConnection`、`TestReconnectReportsLastSeqAndDropsDuplicates`、`TestResumeAckCompletesReconnect`；集成 `gateway.TestTakeoverOnDevStores`、`TestReconnectOnDevStores` |
| FR-AOI-001 可见范围 | 进出滞回；半径间抖动不闪；移除；上行不带客户端视图字段；网格结果等于暴力解；进图当场算视野；场景视图 | `world/aoi.TestHysteresis`、`TestJitterBetweenRadii`、`TestRemoval`、`TestNoClientViewFields`、`TestGridMatchesBruteForce`、`TestUpdateAllocs`、`TestAdmitBetweenUpdates`；`world/scene.TestSceneViews`、`TestSceneSyncPhase`。DEC-2026-152：可见范围约 40 米所有平台相同，PC 默认取景约 25 米只是客户端取景 |
| FR-CBT-003 命中几何与目标合法性 | 四种形状边界；目标上限固定顺序；提交时刻按权威位置判定；预警形状与判定形状一致；安全区；玩家对玩家不可攻击 | `rules/combat.TestShapeContains`、`TestMultiTargetHits`；`world/combat/hit.TestSelectCapsByDistanceThenID`、`TestHostile`；`world/combat/cast.TestSubmitRejections`、`TestDashJudgesAtActualLanding`；`world/scene.TestSceneSafeZone`、`TestSafeZones`、`TestCombatStatePVPWindow`、`TestUplinkHasNoDamageFields`。追踪矩阵（`00_governance/04`）里该需求验收仍写“待补”，预警识别率类用例要等 UX 试玩 |
| FR-MOB-001 怪物实例与刷新 | 按模板生成怪物；从模板取行为；死亡 | `world/scene.TestMonsterFromTemplate`、`TestMonsterBehaviourFromTemplate`、`TestMonsterDeath`、`TestW01SpawnPools`、`TestPopulationCountsPlayersAndMonsters` |
| FR-MOB-002 怪物行为 | 仇恨半径、威胁、N01 与 N02 行为、追击离开范围回位、目标消失、卡住或无路径；多只追击分散站位（ISS-173，占位） | `world/scene.TestMobAggroRadius`、`TestMobThreat`、`TestMobN01`、`TestMobN02`、`TestMobLeashReturn`、`TestMobOutOfZone`、`TestMobStuckOrNoPath`、`TestMobTargetGone`；`world/ai.TestDecisionBudget`、`TestSpreadFiveChasersKeepApartAndStrike`、`TestSpreadAloneMatchesNoSpread`、`TestSpreadWallFallsBackToStandableSlots`、`TestSpreadDeterministic` |
| FR-SPAWN-001 刷新池 | 补满存活上限；刷新窗口内补怪；点位合法；预算延后；木桩只放一次；调参 | `world/spawn.TestFillsToAliveLimit`、`TestRespawnWithinWindow`、`TestSpawnPointsLegal`、`TestBudgetDefers`、`TestPlacementRequired`、`TestTrainingDummiesPlacedOnce`、`TestTuneAliveLimitAndRespawnScale`；`world/scene.TestW01SpawnPools`、`TestW01BandsShort` |

### 4.4 `make e2e`：试玩清单对应的 Playwright 脚本

结论：**待测**。P1-C14（`e2e/p1/` 覆盖试玩第 1～16 步、两个浏览器互相看见、合力打死同一只怪、断线重连、真实浏览器量测 HUD 遮挡）在 C.md 里未勾，归前端会话；本报告不跑 `make e2e`，只记录现状。试玩第 17～20 步（GM 试验场）依赖 P1-D08（页面）、D15～D17，同样未勾。试玩清单的人工走查也未做，需要主持人在部署版本上走；其中涉及手机的步骤（第 5、6 步的摇杆）按 DEC-2026-146 改为 PC 的 WASD 与点地。

### 4.5 P0 结转项（DEC-2026-104、105）

| 项 | 结论 | 证据与说明 |
|---|---|---|
| CBT-B05 报告，软克制按 DEC-2026-105 | **待 A21、D18** | P1-A21（时间轴内核加位置、移动、开局距离与地形）进行中，P1-D18（高水平策略、跨档、报告）未开始。内核没有移动与地形前只出报告不判定（DEC-2026-105⑥）。例外附表见 §6.2 |
| CBT-B03 八功法极端合法构筑扫描 | **有报告，口径待裁决** | `docs/tasks/P1/gate-CBT-B03.md`（P1-D19，`make sim-extreme`，种子 1，配置哈希 `086e9271e848…`）：高下限（刚满足 G3 的资质下限）32 个构筑全部在硬上限内；资质取天然上限的 64 个构筑全部越过硬上限，PVP EHP 比 2.41～3.21、PVE DPS 比 1.88～2.48。建议按“资质不超过稀有档”的常规范围判定（该范围内八功法全部通过），收藏尾部列观察项。ISS-158 待裁决；P1-D23 在拟资质边际递减与神品系数（只出报告，不阻塞试玩）。按字面全部合法空间则 CBT-B03 不通过 |
| G2 周期与凡品魂维修价目（P1-D20） | **通过** | `proposal-d20.md`“第二步正式复测”：G2 P50/P90 32.64 / 58.18（2 万）、32.66 / 58.36（100 万），在 ≤33 / ≤66 内；G3 114.18 / 261.33（只复测，目标 120 / 240 并列）；凡品魂维修封顶前 0 格超上限；`loot` 检验 155 项 0 越界、`ledger` 0 超限、`economy` 365 / 365 日账本闭合、`design-check` 210 键 0 差异、强化占比七档 within。遗留：黄级灵品魂 5 格封顶前仍超（比值 1.47～1.87，ISS-146，归 P2）。全量复测 38 分 26 秒超 30 分钟线，P1-D21 提速后 **7 分 4 秒**（`perf-d21.md`，报告除时间行外逐字节相同），不再需要性能任务 |
| 5v5 | **延后（只记录）** | DEC-2026-106⑧、ISS-131：P1-D18 报告给首杀用时、团灭用时、队伍胜率三列，不判定 |

## 5. P1-G04 性能与安全基线

| 子项 | 结论 | 证据 |
|---|---|---|
| `BenchmarkZoneTick`：200 角色加 60 怪，单次循环 P99 ≤15 毫秒，10 分钟无积压 | **本机通过；开发机实测延后到大版本（不阻塞）** | 基准在 `world/bench_zone_test.go`（w01，200 名来回走动并按普攻间隔攻击的角色加 60 只怪，全员无敌）。P1-A20 交付说明：本机单 tick P50 1.13 毫秒、均值 1.25 毫秒；开着结算明细订阅 P50 1.17、均值 1.35 毫秒（+3%、+8%，线 10%）。P1-D13 进度说明与 A.md 他方请求：本机约 1.1 毫秒/tick、P99 约 1.7 毫秒，分配约 3100 次/tick（八成在 `world/sync` 逐玩家构造帧）。本机多会话负载下波动 ±20%。**开发机上的 10 分钟无积压**要读循环指标：`GET /gm/v1/loop-metrics`（DEC-2026-151②已可经运维端口只读读取，须 GM 口令，玩家端口 404），并要先用 GM 把 w01 刷到 60 只；两项都要 GM 口令，待主持人。复核结论：15 毫秒的工程初值余量充足，建议保留（ISS-046）。`BenchmarkSync200` 本机低负载 3.04 毫秒（线 5），开发机空闲复测未做。弱网 10 分钟的假时钟测试 `scene.TestWeakNetworkTenMinutesSEC004` 通过，但不等于真实开发机 |
| 100 个机器人 10 分钟，受理延迟 P95 ≤250 毫秒，无错误日志 | **延后** | DEC-2026-152①：100 人压测延后到大版本，测试账号届时由总指挥自行注册，不阻塞 P1。已有的小规模实测：9～10 个机器人 10 分钟（hunt、路径移动）无异常退出、错误 0；移动受理 P95 18.6～24.5 毫秒，技能受理 P95 65.1～78.4 毫秒，心跳往返 P95 25.6 毫秒（P1-D09、D13 进度说明）。批量建号 GM 接口（`ProvisionBotAccounts`，DEC-2026-142①）已部署，`make load-p1` 就绪。w01 容量 150 复核与下行预算是否截断（`moves_truncated`）也随之延后 |
| 抓包确认密码不以明文落库或落日志 | **测试通过，抓包待主持人** | `account.TestRegisterStoresOnlyArgon2idHash`（库里只有 Argon2id PHC 串）、`TestRegisterLogsNoPasswordAndEmitsEvent`（日志与事件不含密码）。传输层抓包实测未做（走 https/wss 端口才有加密，玩家端口的 http 仅限开发内网，P1 试玩用） |
| Origin 不在白名单的连接被拒 | **测试通过** | `gateway.TestOriginRejected`；部署侧 `SHJ_ALLOWED_ORIGINS` 取站点地址（D12），真机抓包待主持人 |
| 超过 16384 字节的帧导致断开 | **测试通过** | `gateway.TestOversizedFrameDisconnects`、`TestHugeDeclaredFrameRefused`、`TestUnmaskedFrameRefused` |

另：基准回退（`make check-bench`）不再跳过要等基线文件，ISS-170 待主持人在“开发机或持续集成专门环境比较”“`benchstat` 显著性加宽门槛”“只对稳定的一小组设门槛”中选。DEC-2026-142② 已定方向（开发机 `check-main` 空闲时跑、5 次取最小值、门槛 30%、基线从开发机生成），执行要 ssh，未授权。

## 6. 附表

### 6.1 P1 遗留到 P2 的清单（与 `docs/tasks/P2/README.md` P2-S00“P1 结转项”对齐）

“P2-S00 已列”指该文件当前文字已写；“需补”指 P2 文件里没有，门禁关闭时要补进去。

| # | 遗留 | 来源 | P2-S00 |
|---|---|---|---|
| 1 | combattest 夹具按装备造施法者（TR-07）、强制暴击、治疗期望随 P2 对应任务放开 | DEC-2026-139、P1-A18⑤ | 已列 |
| 2 | 治疗 `Context.Heal`（现返回 `ErrUnsupported`）随治疗类技能实现 | P1-A17 | 已列 |
| 3 | ISS-155、ISS-156 的 UX 定值（头顶名字与生命条样式、HUD 临时处理） | P1-C 线 | 已列 |
| 4 | 账号级 `is_test` 字段与市场、交易、邮件拒绝规则，须在任何资产流转之前完成；`bot_` 前缀账号迁移时标为测试 | DEC-2026-151① | 已列 |
| 5 | P2–P9 任务文件里 844×390 与摇杆的验收改 PC 尺寸，手机项标“移到 P9” | DEC-2026-146 | 已列 |
| 6 | 回春 PVP 群体治疗超时（矩阵 3 格阻塞）列为 P2 门禁回归项 | P1 README 合同变更（P1-S00） | **需补**（`P2/README.md` 里搜不到“回春”） |
| 7 | 体修、丹修、御兽技能的团队与站位机制、毒经金丹节点写进 P2-F02～F04 测试先行 | P1 README 合同变更 | 需确认已写进 F 线文件 |
| 8 | 门派技能与神通补 `telegraph_asset`（DEC-2026-145）并进阶段范围清单，消除 CFG-X-SKILL-TELEGRAPH 的 21 条警告（升回阻塞，DEC-2026-153①） | 本报告 §2.2 | **需补** |
| 9 | ISS-146：黄级灵品魂维修 5 格封顶前仍超上限 | P1-D20 | **需补**（P2 文件无此项） |
| 10 | ISS-169 实体碰撞半径给值、ISS-167 位移遇敌停位口径、ISS-164 `cancel_rule` 含义、ISS-171 手感参数值（缓冲 150 毫秒等）、ISS-173 追击站位 | 设计待确认或待给值 | **需补**（试玩后由设计确认） |
| 11 | CBT-B03 口径（ISS-158）与资质尾部压缩（P1-D23）的裁决与回写，必要时 P2 起的装备数值任务承接 | gate-CBT-B03.md | **需补** |
| 12 | 基准基线与 `check-bench`（ISS-170） | P1-D13 | **需补**，在 P2 开工前定方案 |
| 13 | CFG-CHK-001 的 `social/vein_tax_rules`（P6）、`pk/extraction_rules`（P4）随阶段清零；CFG-CHK-013 `release.yaml` 最迟首次发布前清零（P8） | DEC-2026-104④ | 随各阶段 |
| 14 | 100 人压测与 w01 容量 150 复核 | DEC-2026-152① | 延后到大版本 |
| 15 | 手机适配与手机端视野手段（PVP 场景提供同等可见范围的手段） | DEC-2026-146、152② | P9 |
| 16 | P1-C14（e2e）、P1-D08、D15、D16、D17、A21、D18、D09 末项（埋点测试标记）、D13 余项、C19 若在 P1 关闭时仍未完成，逐条在此补列 | 任务清单 | 门禁关闭时补 |
| 17 | 世界时钟修复后在开发机复测偏差；部署脚本加 NTP 偏差超过 1 秒告警（若核查证实开发机系统时间为根因） | DEC-2026-142③ | 随 D13 |

### 6.2 软克制例外登记（DEC-2026-105③）

每条一行：双方、开局距离、地形、克制机制、反制手段、两种策略胜率与种子数。**目前无数据，待 D18**（A21 完成后由 `shj-sim` 高水平策略产出）。每个功法作为强势方或弱势方合计最多 2 条，超出即定位需调整。

| 强势方 | 弱势方 | 开局距离 | 地形 | 克制机制 | 反制手段 | 固定策略胜率 | 高水平策略胜率 | 种子数 |
|---|---|---|---|---|---|---|---|---|
| 待 D18 | | | | | | | | |

### 6.3 P1 期间的 DEC 清单（DEC-2026-104 起，只列编号与标题）

| 编号 | 标题 |
|---|---|
| 104 | P0 门禁附条件关闭 |
| 105 | CBT-B05 软克制判定框架 |
| 106 | P1-S00 待裁决项结论 |
| 107 | 单位后缀、反作弊码与地图几何归属 |
| 108 | 账号与角色存储草案结论 |
| 109 | 地图源文件草案码与投射物判据 |
| 110 | 技能条件未满足错误码与私有试验场实例接口 |
| 111 | 地图烘焙工具口径 |
| 112 | G2 周期调参与凡品魂维修价目 |
| 113 | 运行参数草案与角色名词表注入 |
| 114 | 剑修技能占位值与预警表现引用 |
| 115 | 客户端设备 ID 存放与账号接口口径 |
| 116 | 客户端请求超时参数 |
| 117 | 启动检查、版本校验与首屏体积 |
| 118 | 登录前下载总量与选角细则 |
| 119 | 怪物模板、资源清单与占位值 |
| 120 | 本地移动预测细则 |
| 121 | 攻击距离下发与输入占位 |
| 122 | 账号链路跟进 |
| 123 | 世界渲染接入细则 |
| 124 | 进入世界装配与目标框 |
| 125 | CBT-B03 极端构筑判定口径 |
| 126 | 预警 Schema |
| 127 | 共享几何包 |
| 128 | S04/S06 合入后的协议任务拆分 |
| 129 | 最终移速封顶与移动配置键 |
| 130 | 移动延迟补偿上限与速度窗口断开码 |
| 131 | 怪物层级取值、复活点名称与技能栏变更推送 |
| 132 | DEC-2026-118⑤ 的落实方式 |
| 133 | 断岳距离与 `cancel_rule` 含义 |
| 134 | 检查提速 |
| 135 | 伤害结算分配次数与可刷新怪物模板 |
| 136 | 怪物行为参数与死亡复活口径 |
| 137 | 极端构筑 EHP 比的处理方向 |
| 138 | 开发机 TLS 方案 |
| 139 | combattest 夹具的后续能力归属 |
| 140 | 单次命中修正与位移类技能结算顺序 |
| 141 | 位移落点、位移归属与碰撞半径 |
| 142 | 压测账号、基准回退与世界时钟 |
| 143 | 方向类单体位移技能的命中规则 |
| 144 | 角色名细分错误码与重用请求号 |
| 145 | 技能预警只给有明显前摇或带区域的技能 |
| 146 | PC 优先，手机适配移到 P9（用户决定） |
| 147 | 核心手感提前（用户决定） |
| 148 | 持续普攻与普攻起手 |
| 149 | 地图源文件增加地表材质层 |
| 150 | 普攻后摇可被技能打断 |
| 151 | 测试账号标记与循环指标转发 |
| 152 | 100 人压测延后；PC 放宽取景红线；默认镜头 25 米（用户决定） |

（台账里 DEC-2026-119 以后若有未列入的编号，以台账为准。）

### 6.4 仍“待裁决”或“待设计给值”的 ISSUE（`docs/tasks/ISSUES.md`，P1 相关）

| 编号 | 事项 | 状态 | 归属 |
|---|---|---|---|
| ISS-158 | CBT-B03 合法构筑范围与资质尾部越界（报告 `gate-CBT-B03.md`§7） | 待裁决（总指挥 2026-11-29 先接受按常规范围判定的方向，P1-D23 拟定参数） | 主持人；D 线 |
| ISS-164 | `cancel_rule` 三个取值的含义设计未写，暂定 DEFAULT 与 BEFORE_COMMIT 前摇内可取消、NONE 不可取消 | 待处理，P1 试玩后由设计确认 | 设计 |
| ISS-165 | 复活恢复 50% 的取整方式（暂向下取整、最少 1） | 待设计确认 | 设计；P4 |
| ISS-167 | DASH 类位移遇敌停在身前还是穿过（暂停在身前一个碰撞半径） | 待设计确认 | 设计；A21 |
| ISS-169 | 实体碰撞半径无配置键与取值（占位 0.5 米） | 待设计给值 | 设计；D 线参数 |
| ISS-170 | 基准回退的“空闲机器”在本仓库不存在，基线未提交 | 待主持人定方案（DEC-2026-142② 已定方向，执行要上开发机） | 主持人；D 线 |
| ISS-171 | 手感支撑参数：输入缓冲 150 毫秒、开发环境下行预算、GM 刷怪上限、受击重档名单、`recovery_ms` 与怪物移速的空值行 | 待设计给值，均为占位 | 设计；A、D 线 |
| ISS-173 | 多只怪追击的站位与间距（`WORLD-RUNTIME-V1` 占位） | 待设计给值 | 设计；A 线 |
| ISS-144 | 死亡后 15 分钟匿名状态无配置字段 | 待处理，归 P4 | P4 |
| ISS-146 | 黄级灵品魂维修 5 格封顶前超上限 | 登记，归 P2 | P2 |
| ISS-125 | 来源占比结构偏差 | 归 P7-S00 | P7 |
| ISS-129 | `world/caves.map_id` 引用待洞天地图录入后打开 | 归 P4、P7 | P4、P7 |
| ISS-141 | `accounts.age_band` 值域与未成年保护 | 归 P8 | P8 |
| ISS-134 | 锁号骚扰风险（登录限流锁定期间正确密码也拒） | P1 接受，P8 安全复核 | P8 |
| ISS-166 | 压测账号：批量建号接口已部署，待 100 账号验证 | 随 100 人压测延后 | 总指挥；大版本 |
| ISS-131 | 5v5 判定标准 | 已按 DEC-2026-106⑧ 拟定，待团队机制进内核后确认 | D 线（D18） |
| ISS-118 | 内核加位置、移动、地形后 CBT-B05 才能判定 | 随 P1-A21、D18 | A、D 线 |

## 7. 阻塞门禁关闭的事项与建议归属

| # | 事项 | 影响门禁 | 建议归属 |
|---|---|---|---|
| 1 | ~~`make data-check` 29 条阻塞~~ 已处理（DEC-2026-153①②，2026-12-01 复核：阻塞 0）；剩 21 条门派技能预警警告，随 P2-F02～F04 补齐 | G01 | 已关闭；余项 P2 |
| 2 | 集成测试通过，但开发机上临时 schema 与键前缀已删除的现场核对未做（§2.3） | G01 | 主持人确认 |
| 3 | P1-C14 e2e 与试玩清单人工走查；第 17～20 步依赖 D08、D15～D17 | G03 | 前端会话（C14）；D 线（D08、D15～D17）；主持人（人工走查） |
| 4 | P1-A21（进行中）与 P1-D18（未开始），CBT-B05 报告与软克制例外附表 | G03 | A 线、D 线 |
| 5 | CBT-B03 口径裁决（ISS-158）与 P1-D23 | G03 | 主持人裁决；D 线 |
| 6 | ~~SEC 测试名补编号~~ 已处理（DEC-2026-153④，门禁文字不放宽，测试改名带编号，见 §4.1、§4.2） | G03 | 已关闭 |
| 7 | 开发机上 `BenchmarkZoneTick` 对应场景 10 分钟无积压与 P99（循环指标），`BenchmarkSync200` 空闲复测 | G04 | 延后到大版本，与 100 人压测同批（含开发机世界时钟偏差复测），P1 门禁标“延后”，不阻塞 |
| 8 | 抓包确认（密码、Origin） | G04 | 主持人 |
| 9 | 基准基线（ISS-170） | G01（check-bench 跳过）、G04 | 主持人定方案并授权上开发机 |
| 10 | P2-S00 补回春群体治疗回归项、ISS-146、telegraph 补全等（§6.1 标“需补”各条） | 门禁关闭后的交接 | 主持人（P2-S00） |

## 8. 本次修改

初稿：只新增本文件，并在 `docs/tasks/P1/README.md`“阶段门禁”处加一句“初稿见 gate-report.md”，没有改代码、测试、配置、数据或任务勾选。

2026-12-01 复核（DEC-2026-153）：①怪物三技能补预警，CFG-X-SKILL-TELEGRAPH 以阶段范围清单为“已上线”依据，清单外降为警告；CFG-CHK-011 改核对表现键清单（§2.2）；②`make check` 加 data-check 一步，`make check-quick` 在 `data/` 有改动时也跑（合同变更见 `P1/README.md`）；③SEC-001、002、004、005、007 与 TC-DOT-001、TC-CAP-003/004 的运行时测试改名带编号（§4.1、§4.2）；④开发机侧的循环 P99、10 分钟无积压等按 DEC-2026-153⑤延后，状态不变。门禁复选框仍未勾。
