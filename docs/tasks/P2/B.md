# P2 B 线：资产、成长、商店与任务（服务端）

本阶段目标：按正式合同一次做对资产内核，并在它上面做出背包、穿戴、仓库、击杀结算入账、境界成长、NPC 商店与回购、传送收费、任务与奖励、主线第一章与新手引导、角色删除恢复和设置存储。

拥有目录：`server/internal/{account,gateway,api,persist,asset,domain}/**`、`server/internal/rules/{realm,item,econ}/**`、`proto/shj/v1/{account,asset}*.proto`。

共同约定（每条资产类任务都适用，任务里不再重复）：

- 资产事实只以 PostgreSQL 已提交的事务为准。一个资产命令一个事务；不允许先改内存或 Redis 再补写数据库。
- 每个资产命令的测试至少覆盖四种情况（这四类齐全是每条资产类任务完成标准的一部分）：成功；同一 `request_id` 重复提交（返回原结果，不二次执行）；并发冲突（两条命令抢同一实例或同一余额，只有一条成功，另一条明确被拒）；事务中途失败（用故障注入让提交失败，断言实例、余额、限购计数、账本都没有变化）。
- 结果只用技术合同§2 的五种：`SUCCESS`、`REJECTED`、`FAILED_RETRYABLE`、`FAILED_FINAL`、`UNKNOWN`。状态机的状态名照 `05_technology/02`。
- 每笔货币与物品的产生和消失都写账本，带来源分类（`06_data/03`§2 的 `source_class`）和业务引用。
- 多个对象加锁按技术合同§2 的类型序表，同类型按稳定 ID 升序。
- 钱包金额、材料数量用整数；余额不足在锁内检查。
- 世界态前置条件（距离、战斗状态、读条）由 A 线在地图循环里检查，本线不读世界内存；本线只检查资产与规则态条件。
- 集成测试连开发机的真实 PostgreSQL，用临时 schema。

## 任务

- [x] **P2-B01 物品实例、堆叠与位置**（M；依赖 P2-S03、P2-B17）
  - 说明（DEC-2026-163②）：物品实例与堆叠批次共用 `items` 表（迁移 00010，P2-S03 已落地），装备生成输入另放 `equipment_instances`（草案 00014）；不再分两张表。资产请求的账号作用域（账号级命令按 `(account_id, request_id)` 唯一，DEC-2026-163①）随首个账号级命令任务补迁移。
  - 依据：`05_technology/02`§3；`02_requirements/15`§5、§6.1；`02_requirements/07`§15.1；`06_data/03`§5 的 `asset.instance.created`、`asset.instance.moved`、`asset.instance.destroyed`；FR-ASSET-001、FR-ASSET-002、FR-LOOT-001
  - 测试先行：
    - [x] `persist/migrations`：迁移从 P1 的库前向执行成功
    - [x] `asset/instance`：非终态实例恰有一个位置和一个所有者；数据库约束能挡住直接写入第二个位置
    - [x] 终态实例（已消耗、已销毁）不能再移动、穿戴或作为输入
    - [x] 位置迁移只允许显式登记的边；读到不认识的位置枚举值时拒绝变更，不当作背包处理（TX-014）
    - [x] 堆叠：同模板、同绑定、同来源类别才合并；拆分与合并前后数量守恒，保留来源与最严格绑定；不同绑定状态不混堆
    - [x] 每次创建、移动、销毁各写一条实例账本，带请求 ID、根事件、前后位置、配置哈希
    - [x] 新实例必须指向合法的生成根事件，缺失时创建失败
    - [x] 实例的乐观版本：带旧版本号的命令被拒并返回当前摘要
  - 实现：
    - [x] 迁移：物品实例（装备字段照装备专项§15.1 全量建，含本阶段不用的强化、重铸、税权引用列）、堆叠批次、容器、实例账本
    - [x] `asset/instance`：创建、移动、销毁、拆分、合并的事务内原语（只在事务里被调用，不单独提交）
    - [x] 发 `asset.instance.created`、`asset.instance.moved`、`asset.instance.destroyed`
  - 完成标准：测试通过；BASE-B01 的对账查询（位置唯一）在本任务的测试数据上零差异
  - 合入说明（2026-12-02）：迁移 00014 `equipment_instances`、00015 `item_events`（加 `items` 终态守卫触发器），与草案的差别见 `persist/README.md`§8.10.1–§8.10.2 与本阶段合同变更表。分工：`asset/instance` 放位置枚举与登记边、堆叠规则、根事件校验、错误码映射和五个原语，原语只经接口 `instance.Store` 读写（接口定义在使用方）；`persist/itemdb` 是它在一个已开事务上的 PostgreSQL 实现（不开始、不提交事务），另有 `LoadEquipment` 与 BASE-B01 对账 `Reconcile`。连库测试在 `persist/itemdb`（含并发抢同一实例只一条成功、反向加锁 50 轮无死锁、事务中途失败无残留），离线测试用内存 `Store`。事件由 `Op` 收集，调用方在提交成功后发出（P2-B03 接 Sink；事件登记见 `D.md` 他方请求）。堆叠上限由调用方从 `item_templates.stack_limit_count` 读后传入，代码不写数值。“合法生成根事件”暂按 `<kind>:<ref>` 种类清单校验（ISS-231）。本任务不含锁定物品的操作限制、绑定能进哪个仓库（15§7）与容量扩展，归 P2-B05、B07

- [x] **P2-B02 钱包与账本**（M；依赖 P2-S03、P2-B17）
  - 依据：`05_technology/02`§4；`02_requirements/11`§2；`06_data/03`§6 的 `wallet.entry.posted`；`06_data/04`§10.1 的 `currencies`；FR-ASSET-001、FR-ASSET-002、FR-ASSET-003、NFR-REL-001
  - 测试先行：
    - [x] `asset/wallet`：每次变动写一条不可变分录（币种、方向、金额、变动前后余额、业务类型与业务 ID、分腿、对方、来源分类、请求 ID）；余额等于分录累计
    - [x] 同一 `business_type + business_id + leg` 只能有一条分录，重复写入被唯一约束挡住
    - [x] 余额不足在锁内检查：两个并发扣款合计超过余额时只有一个成功，余额不为负
    - [x] 没有“直接设置余额”的函数；数据库层面对余额列有非负约束
    - [x] 冲正用新分录引用原分录，不改原分录
    - [x] 来源分类缺失的入账被拒
    - [x] 预留额：可用余额等于余额减预留；预留在事务结束时释放
  - 实现：
    - [x] 迁移：钱包、钱包分录（P2-S03 已落地 00011、00012，本任务不另写迁移）
    - [x] 灵石钱包（角色维度）；玄玉钱包的表结构建好但本阶段没有入口
    - [x] 发 `wallet.entry.posted`（事件登记见 D 线他方请求）
    - [x] 补充（ISS-230 暂定）：`GM`、`TEST` 来源的入账只进测试账号的钱包；测试标记经 `TestAccounts` 接口读取，实现为 P2-B17 的 `persist/accountdb.Store.IsTestAccount`（集成测试即用它）
  - 完成标准：测试通过；`BenchmarkWalletPost` 单事务不超过 2 毫秒（开发机数据库）。2026-12-02：测试连开发机全过；基准需连库环境变量，`make bench` 不带，尚未在开发机测得数值，待测
  - 对账 2026-12-29：代码与测试已完成（子项全勾，e3b7df38），只差开发机上的 `BenchmarkWalletPost` 数值；`asset/wallet` 的连库测试本次因开发机库停未能复跑
  - 进展（2026-12-30，ISS-170 后续，总指挥裁定先优化不调上限）：画像用连接级计时钩子（`walletdb/roundtrip_test.go` 的 `tracer`，`BenchmarkWalletPostProfile` 报告每次记账的往返数与各语句均时），开发机一次性容器里与库同机、5 次取最小。每个往返约 0.27–0.44 ms，连空的 BEGIN 也要 0.27 ms，耗时主要是往返本身（容器经 host.docker.internal 到库），不是库内执行。

    | 往返 | 优化前 | 优化前均时（µs，最小一轮） | 优化后 | 优化后均时（µs，最小一轮） |
    |---|---|---|---|---|
    | 1 | 钱包所属账号 `WalletAccount`（池，事务外） | 294 | 测试标记一次读 `accountdb.WalletOwnerTests`（池，事务外） | 382 |
    | 2 | 测试标记 `IsTestAccount`（池，事务外） | 281 | — | — |
    | 3 | BEGIN | 265 | BEGIN | 283 |
    | 4 | 锁钱包 `SELECT … FOR UPDATE OF w` | 288 | 锁钱包（不变） | 307 |
    | 5 | 插分录 `INSERT wallet_entries` | 370 | 分录与余额一条语句（`WITH entry AS (INSERT … RETURNING) UPDATE wallets … FROM entry`） | 413 |
    | 6 | 改余额 `UPDATE wallets` | 297 | — | — |
    | 7 | COMMIT | 375 | COMMIT | 393 |
    | 合计 | 7 次往返，`BenchmarkWalletPost` 最小 2.155 ms（5 次 2.155–2.451） | | 5 次往返，最小 1.736 ms（5 次 1.736–1.835） | |

    两项优化：①`walletdb.Tx.WriteEntry` 分录与余额合成一条语句，UPDATE 读 INSERT 的 RETURNING，余额只随分录动；任一约束（分腿唯一、冲正唯一、余额非负、分录自身检查）失败整条语句不生效；另查 UPDATE 恰好改了一行。所有经 `WithTx` 记账的资产命令都少一次往返。②`wallet.Ledger.TestMarks`：`TestAccounts` 若另实现可选接口 `wallet.WalletOwnerTests`（`persist/accountdb.Store` 实现），一条查询读出各钱包所属账号的 `is_test`，仍在事务前经池读（不在事务里占第二个连接），账号测试标记仍只由 accountdb 读；钱包不存在仍回 `ErrWalletNotFound`。没实现可选接口的 `TestAccounts` 照旧两步读。没动的：一个命令一个事务、提交才算数、锁按钱包 ID 排序、余额不足在锁内查、分录带来源分类与请求 ID、BEGIN 与 COMMIT 各一次往返（COMMIT 的落盘不动）。测试：`TestWalletPostRoundTrips`（往返 ≤5，旧实现 7 次为红）、`TestConcurrentSamePostingWritesOnce`、`TestInsufficientDebitWritesNothing`、`TestRejectedWriteEntryLeavesBalance`、`TestPostToMissingWalletIsNotFound`（旧实现上即绿，作保护网）、`accountdb.TestWalletOwnerTests`、`wallet.TestTestMarksUseOneBatchedRead`、`wallet.TestBatchedTestMarksMissingWalletAndFailure`。`tools/bench/caps.txt` 的 `walletdb.BenchmarkWalletPost 2ms` 已启用，`check-bench` 不报 OVER CAP。完成标准达成

- [x] **P2-B03 命令信封、幂等与事务执行器**（M；依赖 P2-B01、P2-B02、P2-S01）
  - 依据：`05_technology/02`§1、§2、§17、§19；`05_technology/01`§4.1 的 `asset_tx.commit_timeout_ms`、§8.2；`06_data/03`§2 的结果映射；FR-ASSET-001、NFR-REL-001、NFR-REL-006、NFR-OBS-006
  - 测试先行：
    - [x] 同一请求并发重放 100 次：只有一次业务提交，其余返回同一结果（TX-001）
    - [x] 数据库提交成功、响应前断开：用同一 `request_id` 重试返回已提交结果（TX-013）
    - [x] 请求结果随业务变更在同一事务写入；事务回滚时结果记录也不存在
    - [x] 多对象加锁顺序固定：故意按相反顺序提交两条互相交叉的命令 1000 次，无死锁
    - [x] 锁超时：不改任何资产，返回可重试结果
    - [x] 同一角色的资产命令按顺序号串行提交；不同角色并行
    - [x] 每条命令的日志与事件带 `request_id`、根事件 ID、配置哈希、服务端 tick（NFR-OBS-006）
    - [x] 网关把资产命令归入“拾取”“背包、仓库、穿戴”两个命令类的令牌桶；超限被拒；重复 `request_id` 按幂等返回不计超限（SEC-005）
    - [x] 补充（DEC-2026-163①）：账号级命令按 `(account_id, request_id)` 唯一，数据库约束测试 `TestAccountRequestIDHasOneResult`
    - [x] 补充（DEC-2026-162）：重连后按 request_id 查询：FOUND 原样返回终态结果（含 REJECTED），执行中 IN_PROGRESS，未到达 NOT_FOUND + `ASSET_REQUEST_UNKNOWN`
    - [x] 补充（DEC-2026-166）：GM 来源入账正式账号钱包被拒，余额与分录都不变；COMPENSATION 缺工单号或审计记录即拒（应用与数据库两层）
    - [x] 补充（ISS-244）：终态结果（含不带视图的 REJECTED、FAILED_FINAL）都在 `pending_cleared` 带上本 request_id
  - 实现：
    - [x] 迁移：资产请求表（幂等键、操作、状态、结果、创建与完成时间）
    - [x] `asset/tx`：事务执行器（开事务、按序加锁、执行处理函数、写结果、提交），结果查询接口
    - [x] 命令处理函数的登记表：每个命令声明自己的幂等键、锁对象、领域事件、错误码（技术合同§19 的交付要求）
  - 完成标准：TX-001、TX-013 通过；SEC-005 中两类资产命令的测试通过
  - 合入说明（2026-12-02）：迁移 00016 `account_asset_requests`（账号作用域，DEC-2026-163①）、00017 `wallet_entries` 加 `ticket_id`/`audit_ref` 与补偿约束（DEC-2026-166）；00008 `asset_requests` 由 S03 落地。草案编号顺延两位，见 `persist/README.md`§8.2。分工：`asset/tx` 放信封（`Command`、`FromProto`、内容哈希）、登记表（`Handler` 声明幂等键、锁、事件、错误码）、执行器（每发起者一条顺序通道、按类型序加锁、处理函数、结果行与业务变更同一事务、提交后发事件；提交阶段出错按 request_id 回查，查到即成功、查不到回 UNKNOWN）与 `Query`；SQL 在 `persist/requestdb`（实现 `tx.Store`）。离线测试用内存 Store，连库测试在 `persist/requestdb`。`walletdb.WithTx` 改收 `walletdb.Querier`，处理函数可直接用执行器的事务。网关把 `PickupRequest`、`AssetCommand` 按 `PICKUP`、`INVENTORY` 桶限流并投递到地图循环，循环里的处理归 P2-B04。提交超时与结果保留期为必填运行配置（ISS-245，D 线录入）；账号锁序 ISS-246；`FAILED_RETRYABLE` 也清待处理标记 ISS-247。本任务不含任何具体命令的处理函数（背包、商店等由各自任务登记）

- [x] **P2-B04 地图循环的资产网关：待处理、异步提交与恢复**（M；依赖 P2-B03、P2-S04）
  - 依据：`05_technology/02`§1.1 的“异步提交与 pending 态”“失败回滚”“被动入账”“禁止事项”；`02_requirements/15`§4；FR-ASSET-001、FR-LOOT-003、FR-NET-002、NFR-REL-002、NFR-REL-003
  - 测试先行：
    - [x] 循环受理命令后立即返回“处理中”，事务在循环外提交，结果投回循环
    - [x] 数据库明确拒绝：循环清除待处理标记与预留，视图回到提交前，返回 `REJECTED` 或 `FAILED_FINAL`
    - [x] 数据库超时：循环保持待处理，按 `request_id` 查询后再定；仍未知时返回 `UNKNOWN`，客户端此时只能查询
    - [x] 资产事务提交前杀掉循环：重启后视图从数据库加载，待处理全部作废，无半边资产（TX-016、ITEM-013）
    - [x] 数据库已提交但循环没收到回执时杀掉循环：重启后按 `request_id` 能查到已提交结果，不重复执行（TX-017、ITEM-013）
    - [x] 待处理期间被标记的实例不能被别的命令使用；被预留的余额不能被别的命令动用
    - [x] 数据库不可用：资产命令明确失败，世界里的移动与战斗不受影响（NFR-REL-002）
    - [x] 重连：客户端拿到完整资产视图与所有仍在处理中的命令列表（FR-NET-002）
    - [x] 视图刷新通知丢失：角色下一次资产命令时照常重读，事实不受影响
  - 实现：
    - [x] 实现 P2-S04 里 `world` 定义的“提交资产命令”“加载与刷新只读视图”接口
    - [x] 提交工作池；每角色顺序号；超时后的查询重试
    - [x] 资产事务耗时、失败、未知结果的指标（NFR-OBS-002 的“事务”一项）
  - 合入说明（2026-12-08）：锁序改为 账号→角色→实例（DEC-2026-168②，ISS-246）；运行配置 `account/params/ASSET-TX-V1`（提交超时、结果保留 7 天为必填，其余工作池与清理参数标占位）与跨表校验 CFG-X-ASSET-TX；过期结果分批清理。`world/port.AssetKernel` 由 `asset/commitpool` 实现（按角色分队列保序、UNKNOWN 后按 request_id 回查、队列满回 WORLD_BUSY），`cmd/shj-gameserver` 适配；地图循环侧是 `world/assets.Gate`（待处理标记、预留、重连视图叠加、刷新通知 `Service.RefreshAssets`），只装在开放地图，试验场不装。只读视图由 `persist/assetview` 从库读取：本任务给出 CONTAINERS（五个容器，未建的容量 0）与 WALLETS 的库内字段，模板派生字段（name_key、品类、品阶、展示属性、存入限制）与回购、暂存、设置视图归 B05、B06、B07、B10、B16。预留额只对写明币种的扣款（`SHOP_BUY`）计算，经 `tx.Command.Reserved` 交给处理函数在事务里校验。世界状态前置校验表（`Gate` 的 `Precheck`）与“有待处理时离图、换图的等待”归 A 线。指标目前由 `commitpool.Pool.Metrics()` 提供并在停服日志输出，尚未接入 /healthz
  - 完成标准：TX-016、TX-017、ITEM-013 通过；故障注入测试进入持续集成
  - 对账 2026-12-29：子项全勾（028bdd04、3fec73a6、d08009f8），但完成标准的 TX-016、TX-017、ITEM-013 只有连库测试（`persist/requestdb` `TestPoolKilledBeforeCommitLeavesNoHalfAsset` 等），开发机库停，本次未能复跑；“故障注入测试进入持续集成”也没有找到专门的入口。任务框暂不勾，库恢复后复跑这几条再定
  - 复跑 2026-12-30（开发机库，-race，persist 全部子包与 asset/commitpool、asset/tx 全过、0 跳过）：TestPoolKilledBeforeCommitLeavesNoHalfAsset（TX-016、ITEM-013）、TestPoolCommittedWithoutReceiptIsFoundNotRunAgain（TX-017、ITEM-013）通过。总指挥裁定 2026-12-30：故障注入的持续集成入口就是 `make test-persist`，进 check-main（开发机库连不上记跳过），接线进行中；接上后勾
  - 完成 2026-12-30：a3b95ebb 加 `make check-persist`（跑 `make test-persist`，含 `persist/requestdb` 的两条故障注入测试）进 check-main；开发机主机、口令文件或库端口不可用时记跳过。该提交的完整检查里 check-persist 通过（198 s）。故障注入进入持续集成，主框勾

- [x] **P2-B05 背包：容器、建角初始资产与基础操作**（M；依赖 P2-B04）
  - 依据：`02_requirements/15`§3.1、§6.1、§6.2；`02_requirements/06`§9 炼气初期一行；`06_data/04`§10.1 的 `inventory_rules`；`07_qa/02`§3.1 的 CORE-001；FR-BAG-001、FR-ROLE-001、FR-ASSET-001
  - 测试先行：
    - [x] 建角事务里同时创建背包、角色仓库、钱包；容量读 `inventory_rules`；同一建角请求重复提交不重复创建（CORE-001 的“初始资产一次性成立”）
    - [x] P1 已有的角色首次进入时补建容器与钱包，只补一次
    - [x] 移动到指定格、交换两格、拆分（数量 1 到当前数量减 1）、合并、整理（提交一个明确的整理版本）
    - [x] 排序不改变实例本身，只更新展示序；同一输入排序结果稳定
    - [x] 锁定与解锁；锁定物不能出售、丢弃；解锁后规定时间内不能做不可逆操作（BASE-B05 在本阶段已有的入口上）（出售在 P2-B10 接入时复用同一检查）
    - [x] 使用消耗品：数量减 1，减到 0 时堆叠销毁；效果由 A 线在提交成功后施加
    - [x] 丢弃：只能逐件提交；锁定物、待处理中的实例、任务物不能丢弃
    - [x] 背包满时任何入包命令被拒且源位置不变（12-30 连库复跑，两类转待领取的例外见下，总指挥裁定）
    - [x] 任务物品进独立任务容器，不占普通格（2f082ec5；连库 `TestPickupQuestItemGoesToQuestBagNotBag`、`TestPickupQuestBagHasItsOwnCapacity` 通过，拾取改选普通背包时两条变红）
  - 实现：
    - [x] `domain/inventory`：上述命令的处理函数；账号基础域 `inventory_rules` 的读取（对账 2026-12-29：ff870885、6be9fa55、57c60998 / `domain/inventory` 离线单测）
    - [x] 按账号共用一个账号仓库容器（P2-B08 使用）（对账 2026-12-29：ff870885，`persist/assetinit` 按账号只建一次 `ACCOUNT_WAREHOUSE` / `asset/instance` `TestAccountWarehouseOwnerChange`）
  - 完成标准：测试通过；每个命令的四类测试齐全
  - 对账 2026-12-29：剩余“背包满时任何入包命令被拒且源位置不变”“任务物品进独立任务容器”两项。实现已在（拾取 `asset/loot/pickup_take.go`、取出、卸下、购买、奖励都回 `BAG_FULL` 或进任务背包），但证据只有连库测试（`TestPickupBagFull`、`TestEquipSwapsWithAFullBag` 等），开发机库停，本次未能复跑，暂不勾
  - 合入说明（2026-12-08，第一批）：
    - 建角事务里建五个容器（背包、任务背包、穿戴、角色仓库、账号仓库），并给每种角色范围币种建一个零余额钱包，写入走 `persist/assetinit`；账号仓库按账号只建一次。
    - P1 角色由 `commitpool` 在首次读视图或首条资产命令前补建（`Deps.Ensurer`），一个进程里每个角色只补一次，失败下次重试。补建的容量按节点 1 算，境界进度表等 P2-B09。
    - 容量配置：`account/inventory_rules` 与参数集 `ACCOUNT-INVENTORY-RULES-V1`。任务背包格数 40 为占位，设计未给。
    - 已接通 `ITEM_MOVE`、`STACK_SPLIT`、`CONTAINER_SORT`，处理函数在 `domain/inventory`。
      - `ITEM_MOVE` 只在同一容器内移动或交换；跨容器走仓库与穿戴命令。
      - 整理不合并堆叠：15§6.2 说整理不改实例，与 `asset_commands.proto` 的 `ContainerSort` 注释（“合并可合并的堆叠”）不一致，已报总指挥。
      - 排序键为占位规则（装备先于堆叠，再按模板、绑定、来源类别、到期、数量大者、ID），设计未给。
      - 同格交换与整理用新原语 `instance.Rearrange`：先把实例停到容量以外的格，再落最终格，绕开 `(container_id, slot)` 唯一索引。
  - 合入说明（2026-12-08，第二批）：
    - 视图派生字段在提交池回复时填（`commitpool` `Deps.Decorate`，`domain/inventory` `Catalog`），不进世界循环：堆叠的名称键与品类，装备实例的名称键、大类与生成输入（读 `equipment_instances`），每个仓库的不可存入原因，容器的容量来源、下一次扩容与容量上限。配置里查不到的模板不填派生字段，视图照常下发，模板 ID 每进程记一次告警日志。
    - 整理不合并（ISS-260 裁决），`ContainerSort` 注释已改；排序键移进配置 `sort.order_ids`，标注占位、设计未给（ISS-261）。
    - 新接通 `STACK_MERGE`、`ITEM_LOCK`、`ITEM_UNLOCK`、`ITEM_DISCARD`、`ITEM_USE`。
      - 合并：超出单格上限的部分留在源堆叠；目标已满回 `BAG_SLOT_INVALID`，与原语的堆叠上限映射一致。
      - 锁定与解锁写 `items.locked` 与 LOCKED/UNLOCKED 账本。解锁冷却 30 秒在参数 `lock.unlock_cooldown_ms`（15§6.2），按最近一条 UNLOCKED 账本的时间判断，不加迁移。
      - 丢弃只收一个目标，只丢背包里的。堆叠可按数量丢，数量 0 表示整件；部分丢弃写一条 DESTROYED 账本，记前后数量。
      - 任务物丢弃回 `BAG_ITEM_NOT_USABLE`：协议没有专门的错误码。（已由下面第三批的 `BAG_ITEM_NOT_DISCARDABLE` 取代。）
      - 使用：只消耗背包里品类为 CONSUMABLE 的堆叠，数量 0 按 1；部分使用写 CONSUMED 账本。效果由 A 线施加。
      - 新原语 `instance.SetLocked`、`instance.Reduce`。
    - 待处理中的实例由地图循环先拒（`ASSET_PENDING`），到不了处理函数。
    - check-cover 未过（asset/instance 76.5%、domain/inventory 32.6%，门槛 80%；main 上 ff870885 起已不达标，原因是 inventory 处理函数只有连库测试、离线覆盖率统计不到），经用户批准（2026-12-08）破例先部署，覆盖率紧接着修。本批最后一个提交已补 `Rearrange` 离线单测，asset/instance 回到 92.7%；domain/inventory 随后改为依赖接口、补内存单测。
    - 前端请求的两个堆叠字段（2026-12-08）：`StackView.realm_tier = 15`（item_templates.realm_tier，不分阶为 0）、`StackView.locked = 16`。锁定覆盖堆叠：15§6.2 的“锁定”列在背包操作里，不区分装备与堆叠；禁止项含“打造消耗”（材料堆叠）；§15 `item_location.lock_state` 按实例 ID，堆叠与装备同一 ID 空间。`items.locked` 本来就对所有行有效，不加迁移；ITEM_LOCK、ITEM_UNLOCK 本来就接受堆叠。拆出的新堆叠保持锁定；锁定状态不同的两堆合并回 `BAG_STACK_MISMATCH`（否则锁定数量能绕过解锁冷却）。锁定的消耗品仍可使用（15§6.2 禁止项没有“使用”）。
    - 总指挥 2026-12-08 三项裁决，已完成：
      - 新错误码 `BAG_ITEM_NOT_DISCARDABLE = 2126`：丢弃任务物（模板类别或任务容器）或 `droppable = false` 的模板时返回（15§5，ISS-264）。装备模板表没有 droppable，装备照常可丢。
      - ITEM_USE 在 P2-A16 前拒绝读条类物品与带冷却组的药品：`item/item_templates` 加 `use_closed`（schema 只允许消耗品、只写 true），归营符、求援烟标、归血散与回灵散各阶都标上；拒绝回 `BAG_ITEM_NOT_USABLE`，不扣物品、不写账本。字段放在模板行上，模板 ID 不会悬空；A.md 的 P2-A16 已记“落地时去掉”。
      - 埋点 `asset.instance.locked` / `asset.instance.unlocked`（BUSINESS，ISS-265）登记进 `telemetry/events.yaml`：instance_id、location、quantity、request_id、state_version（去重用的状态版本），unlocked 另带 unlock_cooldown_until（Unix 毫秒）。重复锁定不发。`asset.instance.created/moved/destroyed` 还没登记进 events.yaml，落盘时会被拒，另需补。
    - “背包满时入包被拒”现在覆盖拆分；取出、卸下、购买、拾取随 B08、B07、B10、B06 各自接入。任务物进任务容器随拾取与任务发放（B06、B13）接入。
  - 复跑 2026-12-30（开发机库，-race，asset/loot、domain/inventory、domain/reward 全过、0 跳过）：背包满拒绝且源位置不变的 TestPickupBagFull、TestEquipSwapsWithAFullBag、仓库与拆分满包用例通过。12-30 两类例外（总指挥裁定）：归营符退还背包满转入待领取（1623b247，TestRefundBagFullGoesToPendingClaims），起始武器与跳过教学发放背包满转入待领取（afcbafb5）；未接暂存的装配仍回 BAG_FULL（TestUseRefundBagFull）。剩“任务物品进独立任务容器”的断言测试待补（总指挥 2026-12-30），补上后勾
  - 任务物进任务容器断言测试已补（分支 b/P2-B05-questbag，待连库复跑后勾）：离线已跑 `asset/loot` `TestPickupContainerKind`、`TestLowestFreeSlotPerContainer`，`domain/reward` `TestBundleGrantContainer`、`TestQuestPieceUsesQuestShelfOnly`、`TestQuestShelfCapacityIsItsOwn`；待连库 `asset/loot` `TestPickupQuestItemGoesToQuestBagNotBag`（背包满仍进任务容器、不占普通格、非任务物不进任务容器）、`TestPickupQuestBagHasItsOwnCapacity`（任务容器按自己的格数满，回 BAG_FULL）

- [x] **P2-B06 击杀结算提交与拾取入包**（M；依赖 P2-B04、P2-S05）
  - 约束（ISS-278）：叠进已有堆叠时一律经 `instance.MergeIn`，发 `asset.instance.merged_in` 并带本路径的 source_type；不另写加数量的路径。拾取路径已由 ISS-293（总指挥 2026-12-10）改为 `instance.Merge`、不发 `merged_in`（产出在结算时按 created 计）
  - 依据：`02_requirements/10`§8 第 10 步、§13.2、§13.3；`05_technology/02`§5；`02_requirements/07`§15；`02_requirements/00`§3 表下说明；`06_data/03`§5、§7 的 `progress.cultivation.changed`；FR-LOOT-001、FR-LOOT-002、FR-LOOT-003、FR-ASSET-003
  - 测试先行：
    - [x] 提交一份击杀结算计划：一个事务里创建全部实例（位置为地面，带归属与到期时间）、写各获得者的灵石分录与修为分录、写掉落审计
    - [x] 同一死亡事件重复提交 100 次：只入账一次，返回同一结果（CORE-003 的“只有一次死亡结算”）
    - [x] 计划里实例字段不合法（模板不存在、品阶越出来源允许范围、缺来源）：整份计划被拒，什么都不写
    - [x] 每个实例的来源类型、来源地图、来源事件、原始所有者、规则版本、随机分支可查（CORE-003 的“可追溯”）
    - [x] 自然掉落的来源分类是 `NATURAL`；装备生成时计提的出售负债随实例记录
    - [x] 拾取：实例从地面到背包，所有者写入；两人并发拾取同一实例只有一人成功（ITEM-001）
    - [x] 拾取重试返回“已拾取”与所有者摘要，不泄露其他信息
    - [x] 背包满：拾取被拒，实例仍在地面
    - [x] 到期销毁与拾取并发：只成功一个分支
    - [x] 事务中途失败：实例、分录、审计都不存在
  - 实现：
    - [x] 迁移：击杀结算、掉落审计、地面掉落状态
    - [x] `asset/loot`：结算提交、拾取、到期销毁三个处理函数；击杀类任务进度的挂接点（P2-B13 使用）
    - [x] 发 `loot.instance.picked`、`progress.cultivation.changed`
  - 完成标准：CORE-003、ITEM-001 通过；审计表能按死亡事件 ID 还原整次抽取路径
  - 合入说明（2026-12-10，4a78cc04）：迁移 00027–00031（`ground_drops`、`kill_loot_audit`、提前落地的 `character_progress` 与 `cultivation_entries`、`equipment_instances.vendor_liability`），与草案的差别见 `persist/README.md`§8.10.1、§8.10.3–§8.10.6 与本阶段合同变更表。`asset/loot`：`SettleKill`（按死亡事件幂等，哈希不同置 `PlanMismatch` 保留第一份；事务前结构、哈希、来源、配置校验）、`Pickup`（服务端构造的 PICKUP 资产命令，子键 = 掉落 ID）、`Expire`、`LiveDrops`；SQL 在 `persist/lootdb`。`cmd/shj-gameserver` 装配 `lootPort`（实现 `port.KillSettler`、`port.GroundLoot`），`world.Deps` 接入由 P2-A12a 做。币种按 `eco/currencies` 的 `id`（`spirit_stone`）。连库测试在 `asset/loot`（18 条）与 `persist`（4 条约束测试）。本任务不推进境界节点（P2-B09），实例按账号的测试标记等 A13 之后（ISS-285）

- [x] **P2-B07 穿戴、卸下与装备属性快照**（M；依赖 P2-B05）
  - 依据：`02_requirements/07`§2、§3、§6；`02_requirements/21`§1、§3；`02_requirements/05`§3.1；`06_data/03`§5 的 `asset.instance.equipped`；FR-EQP-001、FR-EQP-002；`docs/architecture/combat-and-items.md`§3、§4
  - 测试先行：
    - [x] 战斗状态中穿戴、卸下、更换装备被拒并返回明确的错误码，资产不变；脱战后成功（DEC-2026-054）；试验场实例里不受此限制
    - [x] 穿戴校验：门派（武器按门派，其余通用）、部位、境界节点、实例所有权、实例不在待处理或锁定的互斥状态
    - [x] 穿戴非绑定的野外装备后仍是非绑定
    - [x] 同部位已有装备时原子替换：旧件回背包；背包没有空位时整条命令被拒
      - 合同变更（总指挥 2026-12-14，P2-B11b 实现）：改为就地交换，旧件放回新件空出的那一格，同一事务；背包满也能替换（`TestEquipSwapsWithAFullBag`）。只有新件不是从背包来、背包又没有空格时才回 `BAG_FULL`；穿戴现在只收背包里的件，所以替换不再回 `BAG_FULL`
    - [x] 属性快照带版本号；穿、脱、再穿同一件后，面板与第一次穿上时逐项相同（不用逆运算）
    - [x] 同一版本的快照重复送达世界循环不重复加成
    - [x] 快照内容：装备基础属性（按实例节点读模板基础值，乘一次品阶与资质）和直接加面板属性的普通词条；套装、唯一、特殊被动本阶段不计
    - [x] 标准灵品、资质 1.00 的整套装备在节点 1 到 8 各提供该节点攻击 50%、生命 40%、防御 50%（期望值调 `rules/item`）
    - [x] 对比接口：给定背包里一件装备，返回与身上同部位的逐项差值，数值与实际穿戴后的变化一致（CORE-004）
    - [x] 断线重连、配置重载后重新聚合，结果不变
  - 实现：
    - [x] `domain/equip`：穿戴、卸下、对比；属性来源列表由 `rules/item` 生成（放在 `domain/inventory`，见合入说明）
    - [x] 发 `asset.instance.equipped`（带属性差的哈希）
  - 完成标准：CORE-004 的“增减属性按同一公式展示”通过；每个命令的四类测试齐全
  - 合入说明（2026-12-14，4ab46cf5）：
    - 合同（总指挥 2026-12-14）四点：
      - ① 目标格由命令选：`ItemEquip.equip_slot` 可选，填时必须是该件部位的装备位；不填放该部位的装备位，已占用则替换。`07`§2 八个部位、不设第二戒指，每个部位恰好一个装备位（= `slot_id`），“双槽”本阶段不出现。协议不改。
      - ② 初始武器在背包里，由玩家点“穿上”（发放见 ISS-305①，8f2f22ac）。
      - ③ 穿脱提交成功后，世界循环外重读身上装备，较新版本投回循环，整体重算面板并在同一 tick 推一次 `AttributesSync`（同时推 `SkillDamageSync`）。
      - ④ 属性来源拆分（装备/境界/状态）给 UI-CHAR-002：本任务未做，`AttributeDetailRequest` 世界侧仍未接，列为后续。**已补（2026-12-25，a/attribute-detail）**：请求即回完整 `AttributeDetailView`（带 request_id，面板待重算时由本 tick 重算回）；订阅期间每次整体重算推一条（request_id 空，版本同 `AttributesSync`）；取消订阅不回；离开世界清订阅，换图随出战配置带走并在新图快照后推一条；来源拆分由同一次聚合产出（`attr.Context.Attribute`），拆法见 ISS-323。
    - 处理函数放在 `domain/inventory`（`RegisterEquip`）而不是新包 `domain/equip`：与背包、仓库共用同一套事务内工具（同 P2-B08）。
    - 穿戴：命令只认 `target_ids` 里唯一的那件；不是装备或部位不符 `EQUIP_SLOT_MISMATCH`（2131），门派、节点不够 `EQUIP_REQUIREMENT_UNMET`（2130），不在本角色背包 `ASSET_NOT_FOUND`，版本不符 `ASSET_STALE_VERSION`；替换时旧件进背包第一个空格，背包没有空格整条拒绝 `BAG_FULL`（即使新件离开背包会空出一格，按任务原文拒绝）。卸下：`equip_slot` 必填，`target_ids` 必须是该位上那件，空位 `ASSET_NOT_FOUND`，指定背包格被占 `BAG_SLOT_INVALID`，背包满 `BAG_FULL`。结果带背包与装备栏两份视图。玩家自己加的保护锁（ITEM_LOCK）不阻止穿脱；“待处理”由实例版本与行锁保证（并发两条只有一条成功）。
    - 快照版本 = 装备栏容器版本（每次穿脱都加一）。世界只应用更大的版本；进世界前同步读一次放进出战配置（`entity.Loadout.Gear`），读不到拒绝进入（`UNAVAILABLE`），换图、交接随出战配置带走，重连重读，结果与第一次相同。
    - 战斗中穿脱在世界资产网关前置检查拒绝 `WORLD_IN_COMBAT`，不交内核；是否放行读 `pk/scene_rules.equip_change_in_combat`（现全为 false），试验场一律放行。
    - 对比：`ItemCompareRequest` → `ItemCompareReply`。世界循环外读那件（本角色的背包、身上、角色仓库），循环里用同一聚合（`Aggregator.Preview`）算放进该装备位后的面板，逐项差值 = 实际穿上后的变化；不能穿时 `equippable=false` 并带 `block_error_code`；身上该位为空时 `EMPTY_SLOT`。
    - 待确认的假设（设计没写死，没有编值）：穿戴节点要求取“装备实例节点 ≤ 角色境界节点”；对比结论按差值符号判（全增 BETTER、全减 WORSE、有增有减 MIXED），设计里没有战力公式；强化加成本阶段按 0；世界侧角色节点仍是初始节点（境界推进在 P2-B09），领域侧校验读 `character_progress`。
    - 旧测试期望：`telemetry/registry_test` 事件清单加 `asset.instance.equipped`，只增不删。

- [x] **P2-B08 角色仓库与账号仓库**（S；依赖 P2-B05）
  - 依据：`02_requirements/15`§7；`06_data/04`§10.1 的 `inventory_rules`；FR-WH-001、FR-ASSET-001
  - 测试先行：
    - [x] 存取校验容量、绑定、实例版本、角色状态（`TestWarehouseOwnerStatus`）
    - [x] 角色绑定物只能进本角色仓库，进账号仓库被拒
    - [x] 经账号仓库转给另一个角色后，来源、绑定、词条不变（BASE-B06）
    - [x] 正在穿戴、待处理、任务占用的实例不能存入
    - [x] 两条存入命令抢最后一个空位：只有一条成功
    - [x] 删除回收期内的角色，其角色仓库不能被其他角色访问（`TestWarehousePendingDeleteNotReachable`）
  - 实现：
    - [x] `domain/warehouse`：存、取、仓库内整理（放在 `domain/inventory`，见合入说明）
  - 完成标准：BASE-B06 中角色仓库与账号仓库两条路径通过
  - 对账 2026-12-29：剩余“角色状态”校验与“删除回收期内的角色仓库不能被其他角色访问”两项。P2-B16 已勾，但仓库存取处理函数里没找到对删除回收期的检查，也没有对应测试
  - 进展 2026-12-30（分支 b/P2-B08-status；后端协调连开发机库复跑：`TestWarehouse*` 5 项通过、0 跳过；去掉实现时 `TestWarehouseOwnerStatus` 失败，`TestWarehousePendingDeleteNotReachable` 本来就过，是钉住现有行为；回收期内角色自己存取也拒绝（2056）：总指挥裁定 2026-12-30，见 ISS-397；BASE-B06 两条路径 `TestWarehouseDepositAndWithdraw`、`TestWarehouseRules` 连库通过，主框勾）：
    - 存取在事务内、容量检查之前先 `SELECT lifecycle ... FOR SHARE` 锁住本角色行（`itemdb.Store.LockLifecycle`、`warehouse.go` 的 `actorStatus`），删除请求要改这一行，所以与它串行。回收期内的角色自己发起存取：设计写了“不可登录”，没写自己存取，按拒绝处理，`CHARACTER_PENDING_DELETE`（2056）；已永久删除或不存在：`CHARACTER_NOT_FOUND`（2048）。没有新增错误码。
    - 其他角色访问：容器按发起角色解析、实例按所有者校验，本来就够不到别人的角色仓库（`ASSET_NOT_FOUND`），新测试在回收期状态下把这点钉住；账号仓库不受回收期影响。
    - 两个测试要连库，本次只编译通过，未连库运行；红灯证据无（离线全部跳过）。
    - 主框待 BASE-B06 两条路径连库通过后再勾。
  - 合入说明（2026-12-08）：
    - 接通 `WAREHOUSE_DEPOSIT`、`WAREHOUSE_WITHDRAW`；仓库内整理用 B05 的 `CONTAINER_SORT`。
    - 处理函数放在 `domain/inventory` 而不是新包 `domain/warehouse`：与背包共用同一套事务内工具（目标解析、加锁、视图、错误映射），拆包只会复制这些代码。
    - 存取：
      - 整件移动，或从堆叠拆出所要的数量（数量 0 或等于全部时整件移动），落目标容器的第一个空格。
      - 到达时不自动合并（与 ISS-260 一致，合并是单独命令）。
      - 全部条目先检查再改动，一件被拒整条命令被拒。
      - 账号仓库参与时加账号锁，同账号两个角色抢最后一格只有一条成功。
    - 拒绝原因：
      - 角色绑定物进账号仓库：`WAREHOUSE_BINDING_FORBIDDEN`。
      - 锁定物进账号仓库：`ASSET_ITEM_LOCKED`。15§6.2 只说锁定物可存个人仓库，账号仓库是转移路径，所以按不可转移处理。
      - 任务物：`WAREHOUSE_NOT_ALLOWED`。
      - 不在来源容器、或不是本角色或本账号的实例：`ASSET_NOT_FOUND`。
      - 仓库满：`WAREHOUSE_FULL`；背包满：`BAG_FULL`。
    - 待处理实例由地图循环先拒（`ASSET_PENDING`）。
    - 未做：仓库 NPC 距离检查（地图循环还没有仓库 NPC，P2-S04）——2026-12-08 由 P2-A17 完成：地图循环的资产前置检查校验 `npc_entity_id` 是本图仓库 NPC 且在该服务距离内，否则 1060；删除回收期（P2-B16）。

- [x] **P2-B09 修为、境界节点与突破**（M；依赖 P2-B06）
  - 依据：`02_requirements/06`§2、§5、§6、§7、§9；`02_requirements/15`§6.1、§7；`02_requirements/00`§3.3；`06_data/03`§7 的 `progress.cultivation.changed`、`progress.node.reached`；`06_data/04`§5.1；FR-REALM-001、FR-REALM-002
  - 测试先行：
    - [x] 修为入账是分录：来源（击杀、任务）、基础量、各乘区、预算账户；本阶段各乘区为 1
    - [x] 修为达到当前节点需求：小节点自动提升，基础属性按节点表变化；超出节点需求的修为怎样处理、圆满后的修为上限，一律按 P0 `rules/realm` 的结果，本任务不另定规则
    - [x] 节点提升与解锁（技能槽、技能、功法试修）在同一事务生效；同一节点只到达一次
    - [x] 炼气圆满（节点 4）修为满后不自动进入筑基，停在圆满等待突破
    - [x] 突破命令（临时入口，受配置开关控制）：开关关闭时被拒；修为未圆满被拒；成功后进入节点 5
    - [x] 突破成功的同一事务里：背包加 10 格、角色仓库加 20 格，各只加一次；重复提交不再加（BASE-B12）
    - [x] 突破不依赖任何其他玩家的行为（FR-REALM-002）
    - [x] 死亡不扣修为、不倒退境界（本阶段死亡无任何成长侧变化）
    - [x] 节点阈值配置降低后，已有修为按新阈值补结算；阈值提高后不回退已达节点
  - 实现：
    - [x] 迁移：修为分录、角色成长（沿用 P2-B06 提前落地的 00029 `character_progress`、00030 `cultivation_entries`，本任务没有新迁移）
    - [x] `domain/realm`：入账、节点提升、解锁发放、突破；调 `rules/realm`
    - [x] 突破资格检查写成接口，本阶段注入“修为圆满即有资格”，文件头注释写明 P3 换成试炼资格
    - [x] 发 `progress.cultivation.changed`、`progress.node.reached`
  - 完成标准：测试通过；BASE-B12 对炼气到筑基这一次通过
  - 合入说明（2026-12-15，a65153c2）：
    - `rules/realm`：`Credit`、`Settle`、`Breakthrough`。小节点溢出顺延到下一节点；境界边界节点（如节点 4 炼气圆满）和最后节点封顶在需求值，超出部分不再累积（与 P0 仿真一致）。突破后新节点修为从 0 起。门槛下调时读进度即补结算（原因 `RESETTLE`），门槛上调不回收已达节点。
    - `domain/realm` 与 `persist/progressdb`：
      - 修为入账在调用方事务里写 `cultivation_entries`，推进节点，并向 `node_reached` 追加；同一节点只追加一次，事件也只发一次。
      - 解锁由节点推出，`node_reached` 里记 unlock_ids 供审计。
      - 击杀结算经 `loot.Cultivator` 接入，在结算同一事务里推进节点。
    - `REALM_BREAKTHROUGH`：
      - 只锁本角色，不依赖任何其他玩家。
      - 拒绝顺序：`target_node` 不是当前节点 + 1 → `ASSET_STALE_VERSION`；不是边界节点 → `REALM_CULTIVATION_INSUFFICIENT`；开关关闭 → `REALM_BREAKTHROUGH_DISABLED`；没有资格 → `REALM_CULTIVATION_INSUFFICIENT`。
      - 临时开关是新配置 `realm/temp_breakthrough`，只对 dev、test 开放。
      - 容量加成按 `inventory_rules` 两节点的容量差，记在 `bonus_applied` 里只加一次。结果带背包与角色仓库两份视图。
      - 背包和仓库视图里显示的节点，由现有容量反推（`inventory.Rules.NodeOf`）。
    - 世界侧：
      - 进世界前读一次修为与节点，读不到则拒绝进入（`UNAVAILABLE`）。
      - 修为入账或突破提交后，在循环外重读，按 `character_progress.version` 只应用较新的版本。
      - 节点变化时整体重算面板，同一 tick 推一次 `AttributesSync`，并私发 `RealmNodeChanged` 和 `CultivationChanged`。
      - `SelfState.cultivation` 已填。
    - 协议（总指挥同意）：
      - `CultivationState` 新增 `breakthrough_enabled = 6`（边界节点且开关开着）和 `next_unlock_ids = 7`（下一节点本门派的 skill_id）。
      - `RealmNodeChanged.unlock_ids` 按 `skills.class_owner` 只发本门派的。
      - 解锁文案用现有的 `loc.skill.<id>.*`。
    - 遗留：
      - `realm_nodes.unlock_ids` 只列技能。06§9 的其余解锁项（技能槽、功法试修、容量等）还没有配置对象。
      - `node.reached` 的 `effective_hours`、`catchup_flags` 未填，因为还没有有效时长统计和追赶机制。
      - 选角列表的 `realm_node` 仍是初始节点（`account/select.go`）。
      - 突破没有世界侧的战斗中前置检查。
    - 旧测试改动只增不放宽：
      - `telemetry/registry_test` 名单加 `progress.node.reached`。
      - `scene/ground_test` 的 `newGroundRig` 加可选 Config 参数。
      - `asset/loot` 的 `newEnv` 加可选 Deps 参数。
  - P2-B09b 补充修改（ISS-308 裁决，总指挥 2026-12-15）：
    - 突破消耗写扣减分录：突破事务里向 `cultivation_entries` 写一条负数分录（`amount` = −边界节点需求，`business_type = BREAKTHROUGH`，`business_id`/`request_id` = 突破命令的请求号，`leg = char:<id>:breakthrough`，`source_class = SINK`，`base_amount = 0`）。迁移 00038 放开负数并加约束 `cultivation_entries_spend`；原 00038 起的草案顺延一号（`persist/README.md`）。对账：全部分录之和 = 已过小节点需求之和 + 当前节点内修为（小节点按门槛推进不扣减），连库测试 `TestBreakthroughWritesSpendEntry` 证明突破前后与之后再入账都成立。修为变化事件不为扣减另发（`progress.cultivation.changed` 的 source 枚举没有突破，待定）。
    - 突破前置检查（总指挥裁决，待设计复核）：地图循环在资产命令前置检查里拒绝死亡（`WORLD_ENTITY_DEAD`）和战斗中（`WORLD_IN_COMBAT`）的突破，走 NPC 服务的状态要求 `ALIVE`、`OUT_OF_COMBAT`，做法与 B07 穿戴的战斗中拒绝相同；没有新错误码。
    - `progress.node.reached`（突破触发的）按 ISS-285 口径带测试标记：突破处理器按账号经 `IsTestAccount` 取；击杀入账与重结算触发的此前已带。`effective_hours`、`catchup_flags` 仍不填：没有有效时长统计，追赶乘区本阶段为 1，没有现成数据。
    - 选角列表显示 `character_progress.realm_node`，没有进度行的角色显示初始节点。
    - 后续任务（本次不做）：背包、仓库视图的节点改为直接读角色节点，不再由容量反推（`inventory.Rules.NodeOf`）；06§9 其余解锁项（技能槽、功法试修、容量、挂单等）的配置对象。
    - 旧测试改动：`cmd/shj-gameserver` 的 `TestRealmRegisteredAndSwitchByEnvironment` 调 `registerRealm` 多传测试标记读取口（签名变化，断言不变）；`domain/realm` 的 `newEnv` 给 `Deps` 加 `Tests`；`account` 的 `TestRosterAndSelectOnStores` 加断言（有进度行时显示节点 5）。

- [x] **P2-B09c 修为分录的追加裁决：实际到账、应得量、突破发修为变化**（S；依赖 P2-B09b）
  - 依据：ISS-308 追加裁决（总指挥 2026-12-15）；ISS-282；`02_requirements/06`§2；`06_data/03`§7 的 `progress.cultivation.changed`；`persist/README.md`§8.10.6
  - 测试先行：
    - [x] `rules/realm`：边界节点、最后节点封顶时报告截掉的量（`Settled.Capped`）；小节点、突破不截
    - [x] 入账分录 `amount` = 实际到账，`offered_amount` = 封顶前应得量；整笔被截掉时 `amount = 0`；修为变化事件的 `amount` 与分录一致
    - [x] 对账恒等式“全部分录之和 = 已过小节点需求之和 + 当前节点内修为”连库成立：不封顶、边界封顶、整笔封顶、每次突破前后、最后节点封顶；`sum(offered_amount − amount)` 等于截掉的总量
    - [x] 突破扣减发 `progress.cultivation.changed`（source `BREAKTHROUGH`，amount 为负，带账号测试标记），埋点登记表接受；不在枚举里的来源仍被拒
    - [x] 约束：入账 `offered_amount` 必填、`> 0` 且 `>= amount`；扣减 `offered_amount = amount`；已有行回填 `offered_amount = amount`，表仍只追加
    - [x] 门槛调低 → 重结算落在边界被截 → 写 ADJUST 分录（原因 THRESHOLD_RESETTLE）→ 恒等式仍成立：读进度重结算与突破前重结算两条路径各一条连库测试（总指挥 2026-12-15 a)）
    - [x] `ADJUST` 只能是负数、只属于 `THRESHOLD_RESETTLE`、`base_amount = 0`、前后值相符
    - [x] `rules/realm.Held`：已过小节点需求之和 + 节点内修为
    - [x] 00042 之前的行标 legacy，对账入口 `Rules.Reconcile` 遇到 legacy 不判（总指挥 2026-12-15 b)）
  - 实现：
    - [x] 迁移 00042 `cultivation_entries_offered`（含 `legacy`、`ADJUST`）
    - [x] `rules/realm.Settle` 报告 `Capped`；`domain/realm.Credit` 记实际到账与应得量；`lootdb.AddCultivation`（不推进节点、不封顶）应得量 = 到账量
    - [x] 突破处理器发扣减的修为变化事件；`events.yaml` 的 source 枚举加 `BREAKTHROUGH`（待设计复核，ISS-282）
  - 不做：突破事务内调用 `IsTestAccount` 的处理（后续任务，P2 压测前）
  - 合入说明（2026-12-15，f9435c0a）：
    - 迁移 00042：`cultivation_entries` 加 `offered_amount bigint NOT NULL` 与约束 `cultivation_entries_offered`（入账 `offered_amount > 0` 且 `>= amount`；扣减分录 `offered_amount = amount`，这样全表 `sum(offered_amount − amount)` 就是封顶浪费）。去掉 `amount <> 0`，`cultivation_entries_spend` 同步放开入账为 0（只有整笔被截掉的入账是 0）。不新增分录类型。已有行回填 `offered_amount = amount`（临时停用只追加触发器、只写新列），历史封顶行的 `amount` 不改写。原草案 00042–00045 顺延为 00043–00046（`persist/README.md` 顺延记录）。
    - 公式侧只加了“截掉多少”（`rules/realm.Settled.Capped`），封顶规则本身不变；`domain/realm.Credit` 的 `Posted.Amount` 改为实际到账，新增 `Posted.Offered`；击杀入账经 `cmd/shj-gameserver` 的 `realmCultivator` 回给 `asset/loot` 的也是实际到账量。
    - 突破扣减的事件：`amount` = −边界需求、`base_amount` 0、`budget_id` 空、前后节点与节点内修为，带账号与测试标记（测试标记沿用 B09b 的 `IsTestAccount`）。
    - 门槛重结算（总指挥 2026-12-15 a)）：`Reader` 读进度时和突破命令结算当前进度时，若落在边界或最后节点被截，同一事务写一条 `ADJUST`/`THRESHOLD_RESETTLE` 负数分录（`leg = char:<id>:resettle`，业务号为重结算键或突破请求号）；00042 一并放开来源分类与 `cultivation_entries_spend`。`ReaderDeps` 新增必填 `IDs`、`ConfigHash`（分录要用），`cmd/shj-gameserver` 已接。截断分录不发埋点（`progress.cultivation.changed` 的 source 没有对应值，需要时随 ISS-282 定）。
    - 历史行（b)）：加列 `legacy`，00042 前的行回填为 true、`amount` 不改；对账入口 `domain/realm.Rules.Reconcile` 遇到有 legacy 行的角色不判。正式环境不会有这批数据。
    - 旧测试改动（只为新列和新依赖，断言不变、不放宽）：`persist` 的 `TestCultivationLedgerConstraints`、`TestCultivationSpendConstraints` 的插入语句加 `offered_amount`（取 `amount`）；`domain/realm` 的测试辅助 `newReader` 给 `ReaderDeps` 加 `IDs`、`ConfigHash`。
    - 遗留：调低已经走过的小节点门槛时，按新门槛算的恒等式对不上（那部分修为早已用掉，重结算不改），不在本次裁决范围，已登记为 ISS-311 的后续小项（过节点时记下门槛，`Reconcile` 按记下值求和；“已过节点的门槛不追溯”待设计复核）；世界侧 `CultivationChanged.delta` 仍是击杀计划的应得量，封顶时显示的增量与实际不符（世界线的事）；修为变化事件没有带 `offered_amount` 字段（设计 §7 没有，需要时随 ISS-282 一起定）。

- [x] **P2-B10 NPC 商店：购买、限购与误购撤销**（M；依赖 P2-B05）
  - 约束（ISS-278）：叠进已有堆叠时一律经 `instance.MergeIn`，发 `asset.instance.merged_in` 并带本路径的 source_type；不另写加数量的路径
  - 依据：`02_requirements/24`§2、§3、§8.1、§9、§11；`05_technology/02`§8；`02_requirements/15`§8；`06_data/03`§6 的 `npc.store.purchase.completed`；FR-NPC-001
  - 测试先行：
    - [x] 购买一份区域绑定材料：扣配置价格、得到角色绑定材料、日限购加 1（NS-01，用含昆仑商品的测试配置夹具验证原用例数值）
    - [x] 二阶归血散在两个不同区域的商店价格相同（NS-02 前半句）
    - [x] 同一请求并发购买两次：只交付一次、只扣一次、限购只计一次（NS-07）
    - [x] 客户端带旧的商品版本或旧价格提交：被拒并返回新价，不按旧值扣款（NS-12）
    - [x] 余额不足、背包没有合法位置、超过限购、超过库存：各自被拒且什么都不变
    - [x] 限购按角色与业务日计；05:00 重置；跨重置点只重置一次；改名、删除后恢复都不重置限购
    - [x] 限购计数与到账在同一事务；事务失败时计数不变
    - [x] 误购撤销：规定时间内、未使用、未拆分、未合并、未转移时可原价撤销一次，限购额度恢复；与原购买成对冲正
    - [x] 价格按 `ceil(基础价格 × 倍率)`；药品倍率读药品自身的大境界，不读商店所在区域或角色境界
    - [x] 山海城药铺只卖到角色已激活界碑的最高区域对应阶
  - 实现：
    - [x] 迁移：商店订单、限购计数
    - [x] `domain/shop`：购买、撤销；价格计算调 `rules/econ`
    - [x] 发 `npc.store.purchase.completed`（带限购前后值）
  - 合入说明（4dbe9900）：
    - 迁移 00032 `shop_orders`、00033 `shop_purchase_counters`（`character_skill_loadouts` 草案顺延为 00034；与草案差别见 `persist/README.md` §8.10.8、§8.10.9）。
    - 资产命令 `SHOP_BUY`、`SHOP_BUY_UNDO`（`domain/shop`，装配在 `cmd/shj-gameserver`）。购买一个事务内：商品属于该商店且阶已开放（否则 `SHOP_OFFER_NOT_FOUND`）→ `offer_version`（`SHOP_OFFER_CHANGED`）→ `expected_price` 为总价且币种一致（`SHOP_PRICE_CHANGED`）→ 限购与库存（`SHOP_LIMIT_REACHED`）→ 背包（`BAG_FULL`）→ 余额减在途预留（`WALLET_INSUFFICIENT`）→ 扣款、交付、计数、写订单。数量 ≤0 为 `FAILED_FINAL INVALID_ARGUMENT`。新价经拒绝码加刷新后的 `ShopView` 返回。整份能叠进一个同模板、同绑定、来源 STORE 的堆叠时经 `instance.MergeIn`，否则按堆叠上限放进新格子。
    - 撤销：只认本角色 `purchase_request_id`；窗口按商店 `purchase_undo_window_ms_ref`（现 5 分钟）。过期 `SHOP_UNDO_EXPIRED`；已撤销、并入已有堆叠、实例不在背包、已锁定、数量变了、账本有移动以外的记录时 `SHOP_UNDO_NOT_ELIGIBLE`。销毁实例、冲正原扣款、退回原周期限购与库存。
    - 钱包：扣款 SINK/SERVICE_FEE，撤销冲正来源 STORE（待总指挥确认）。库存按商品全服每个重置周期计；超库存复用 `SHOP_LIMIT_REACHED`，视图以 `QuantityCapReason STOCK` 区分。
    - `shop.Viewer` 生成 `ShopView`（价格、限购、库存、重置时刻、最大可买量及原因、近期可撤销购买）；`ShopViewRequest` 的世界侧处理与 `shop_id` 归属校验已登记 A.md 他方请求。
    - 山海城药铺按“NPC 无区域”识别；未激活任何界碑时仍卖一阶。正式 `npc/npcs` 的 region 必填，城内药铺现在录不进来（待登记 ISS）。
  - B10b 合入说明（P2-B10b，按 ISS-300 总指挥 2026-12-14 裁决修改；上一条里的钱包、售罄、山海城三处口径以本条为准）：
    - 钱包：购买扣款记 `SINK`/`NPC_SHOP`（新子类，不与传送等 NPC 服务费 `SERVICE_FEE` 混用）。误购撤销是原扣款的冲正：同一分类与子类的入账，`reverses_entry_id` 引用原分录（原分录的 `request_id` 即购买请求号），分录 `request_id` 为撤销命令自己的请求号，不算新产出，不再用 `STORE`。迁移 00034 `wallet_entries_npc_shop`（子类加 `NPC_SHOP`；`SINK` 只能是扣款或冲正）；原 00034 起的草案各顺延一号（`persist/README.md` §8.2）。`wallet.ReverseIn`：`SINK` 分录只能以 `SINK` 冲正、子类沿用原分录，非 `SINK` 分录不能以 `SINK` 冲正。
    - 售罄：新错误码 `SHOP_STOCK_EXHAUSTED`（2168）：超过本周期全服库存时回它，视图 `QuantityCapReason STOCK` 的不可购原因也是它；限购用完仍回 `SHOP_LIMIT_REACHED`。web 错误码名单与文案同一提交补齐（“该商品已售罄……”）。
    - 阶来源：`npc/shops` 的 SHOP 服务加必填字段 `tier_source: REGION | ACTIVATED_LANDMARKS`（其他服务类型不得有），青丘驿两家商店写 `REGION`；`bind.Shop.TierSource` 取代原来的 `City`，代码只读这个字段。山海城药铺录入时写 `ACTIVATED_LANDMARKS`，未激活界碑时卖一阶。
    - 中立区域：`world/regions` 加 `hub`（`hub: true`，没有 `region_realm`），山海城的 NPC 与地图填它；五区计数（CFG-CHK-009）不含 hub，传送绑定的“每区必有境界”跳过 hub，按区域定价的传送或商品不能指向 hub。正式数据里还没有山海城的地图与 NPC，药铺行等山海城地图录入时再加。
    - 阶未开放与商品不在该店仍同回 `SHOP_OFFER_NOT_FOUND`；web 文案改为“该商品暂不可购买……”。
  - 完成标准：NS-01、NS-02 的价格部分、NS-07、NS-12 通过

- [x] **P2-B11 NPC 出售与 24 小时回购**（M；依赖 P2-B10）
  - 依据：`02_requirements/24`§7、§8.2；`05_technology/02`§8；`02_requirements/00`§3 表下说明；`06_data/03`§6 的 `npc.store.sale.completed`、`npc.store.buyback.completed`；FR-NPC-001、FR-ASSET-001
  - 测试先行：
    - [x] 出售一件基础散件：实例转入回购托管位置，灵石入账；金额按出售公式（期望值调 `rules/econ`）
    - [x] 出售入账只结清该实例生成时计提的负债，不记系统新增
    - [x] 24 小时内回购：扣回购价，恢复同一实例 ID、来源、绑定、词条和历史（NS-08）
    - [x] 背包满或余额不足时回购失败且不扣款，回购项保持有效（NS-09）
    - [x] 出售响应超时后重试、回购响应超时后重试：同一实例，不复制、不双扣（TX-009）
    - [x] 同一出售事务重试只产生一条回购记录
    - [x] 状态只走 `SOLD_TO_NPC → BUYBACK_AVAILABLE → BOUGHT_BACK | EXPIRED_SALVAGED`；到期后才销毁
    - [x] 回购列表满 30 项时再出售：必须先提示，不静默清除最旧项
    - [x] 不收购：锁定物、购买即绑定的商品（卖回价为 0）、任务物、带测试标记的实例；教学装出售价值为 0
    - [x] 批量出售：宝品以上、极品资质、已锁定的不能进入批量，服务端也校验
  - 实现：
    - [x] 迁移：回购条目（到期时间戳）
    - [x] `domain/shop`：出售、批量出售、回购、到期清理任务
    - [x] 发 `npc.store.sale.completed`、`npc.store.buyback.completed`
  - 合入说明（5d6db02f）：
    - 迁移 00035 `buyback_entries`（`character_skill_loadouts` 草案顺延为 00036；与草案差别见 `persist/README.md` §8.10.10）。实例在 `NPC_BUYBACK_ESCROW`、`location_ref_id` 为条目 ID；`expires_at` 为出售提交时刻 + 配置时长的绝对时刻。
    - `SHOP_SELL`：只收本角色背包里的装备实例。出售所得 = 生成时计提的 `vendor_liability`（`rules/econ.SaleProceeds`，教学装为 0），入账 `business_type SHOP_SELL`、来源沿用实例自身来源分类（待确认），事件带 `liability_settled`。拒绝：锁定 `ASSET_ITEM_LOCKED`，解锁冷却内 `ASSET_UNLOCK_COOLDOWN`，其他不收 `SHOP_NOT_SELLABLE`，`expected_total` 不符 `SHOP_PRICE_CHANGED`。堆叠（含购买所得的绑定商品）、套装、唯一、测试标记、任务物不收。批量（多于一件）时 `ACCOUNT-INVENTORY-RULES-V1` 的 `sell.batch_protected_quality_ids`（bao、xian、shen）、`sell.batch_protected_aptitude_band_ids`（superb、natural_limit）及已强化、已重铸件不能进批量。
    - 回购上限：按 DEC-2026-155 先进先出挤掉最早条目（`EXPIRED_SALVAGED`/`EVICTED`，实例销毁）；“先提示”由 `ShopSellPreview.evict_count` 与 `ShopView.buyback.near_full` 给客户端，结果带 `buyback_evicted`。
    - `SHOP_BUYBACK`：冲正出售分录、原实例回到背包最低空位；拒绝 `SHOP_BUYBACK_EXPIRED`、`SHOP_PRICE_CHANGED`、`BAG_FULL`、`WALLET_INSUFFICIENT`，拒绝时条目保持有效。
    - 到期：`shop.Expirer` 按 ASSET-TX-V1 清理节奏逐条单事务关闭（`EXPIRED_SALVAGED`/`EXPIRED`）再销毁，装配在 `cmd/shj-gameserver`。`ShopView.buyback`、`buyback_items` 由 Viewer 填，带每条的 `buyable`/`block_error_code`；`Viewer.SellPreview` 已备好，`ShopSellPreviewRequest` 的世界侧接线待 A 线。
  - B11b 合入说明（ae3ec6e3，按 ISS-306 总指挥 2026-12-14 裁决与追加项修改；上一条里出售分录来源、挤掉回购的确认方式以本条为准）：
    - 迁移 00037 `wallet_entries_vendor_sale`：出售所得记来源 `VENDOR_SALE`，分录带被卖实例原来的来源分类（`origin_source_class`）；回购冲正沿用二者。草案 00037–00044 顺延为 00038–00045（`persist/README.md`§8.2、§8.8）。
    - 协议（只增）：`ShopSell.acknowledged_evict_count = 4`；`AssetCommandResult.costs = 11`、`sell_preview = 12`；`ShopOffer.sell_back_allowed = 23`、`sell_back_price = 24`；`SellBlockReason.PROTECTED = 7`；`ShopSellPreview`、`ShopSellLine`、`SellBlockReason` 移到 `asset.proto`。错误码 `SELL_PROTECTED`（2169，批量出售含受保护件）、`BUYBACK_EVICT_UNCONFIRMED`（2170，实际挤掉条数超过确认数，结果带新预览，换新 request_id 重发）。
    - 一次出售与出售预览最多 30 件（`inventory_rules`），超出：命令 `INVALID_ARGUMENT`，预览世界回 `INVALID_ARGUMENT`。
    - 埋点 `npc.store.sale.completed`、`npc.store.buyback.completed` 的 `npc` 为配置 npc_id（世界网关解析，经 `tx.Command.NPC` 带进内核），实体 ID 在 `npc_entity`。
    - STARTER 来源的出生武器不能出售（`SHOP_NOT_SELLABLE`，预览标不可售）。分解未实现，实现时须拒 STARTER。
    - `costs`：SHOP_BUY、SHOP_BUYBACK、TELEPORT 成功时填花费（货币行 `name_key` = 币种 `display_name_key`、`ref_id` = `currency_id`、正数），`wallet.Ledger.Grants` 统一构造；SHOP_BUY_UNDO 成功时 `grants` 为退回货币、`costs` 为收回物品。
    - 换装就地交换（改 P2-B07，见 P2-B07 测试项注与阶段合同变更表）。
  - 完成标准：NS-08、NS-09、TX-009 通过

- [x] **P2-B12 界碑发现与区域传送收费**（S；依赖 P2-B02、P2-S04）
  - 依据：`02_requirements/24`§6；`02_requirements/09`§7；`02_requirements/15`§11；FR-TELE-001
  - 测试先行：
    - [x] 界碑激活记录按角色永久保存，重复激活不重复写（041aa9a7，`persist/landmarkdb`）
    - [x] 目的地未激活时传送被拒，不扣费（NS-05，用含昆仑的测试配置夹具）
    - [x] 已激活时：扣费与“角色所在地图和落点”在同一事务提交（NS-06）
    - [x] 任一营地传回山海城的费用固定取最低倍率，与角色境界无关（NS-13）
    - [x] 余额不足被拒；事务失败时不扣费、位置不变
    - [x] 成功后用同一 `request_id` 重试返回相同目的地，不再扣费
    - [x] 山海城默认可达；复活与回城不收传送费但记录来源
  - 实现：
    - [x] 迁移：界碑发现（00021，041aa9a7）；00024 位置事务补偿标记与作废记录
    - [x] `domain/transport`：激活、传送；费用调 `rules/econ`
  - 完成标准：NS-05、NS-06、NS-13 通过
  - 进展（2026-12-09）：`rules/econ.TeleportFee`（ceil(base×√r)，50 对五档得 50/71/100/142/200）；`gamedata/bind.BindTransport` 绑定 `npc/transport`（基础费用参数、`r_source` 倍率：DESTINATION_REGION 取目的地图所在区域的 `region_realm`，FIXED_ONE 取 1）；`domain/transport` 注册 TELEPORT 资产命令（界碑、价格与币种比对、余额减在途预留、扣费分录、`relocdb.RelocateIn` 写地图与落点，一个事务）与目的地列表 `Lister.Destinations`（世界侧接线见 `A.md` 他方请求）；`cmd/shj-gameserver` 装配（落点取本进程已烘焙地图的出生点）。`relocdb`：`Fees` 只对非补偿的 TELEPORT 调用（`Chargeable`），回城、复活、区域出口、GM 的 `reason` 即来源；`Compensation` 进幂等比较；补偿事务提交时原请求号（去 `:rollback`）没有记录则同一事务记作废行，迟到的原正向事务回 `REQUEST_ID_REUSED`、不写位置（迁移 00024，`persist/README.md`§8.13）。新表 `world/risk_levels`（六档，行 ID 同 tokens），`npc/transport` 加必填 `currency_id`、`risk_id`，`world/regions` 加 `region_realm`；正式路线数据 D 线录（`D.md` 他方请求）。测试：`domain/transport/teleport_db_test.go`、`relocdb_test.go`、`bind/transport_test.go`、`econ/teleport_test.go`
  - ISS-280 裁决落实（总指挥 2026-12-09）：①`region_realm` 每个区域必填（Schema 必填 + 绑定时全表检查），正式 `world/regions` 按 24§6.1 价目补齐、请 D06 复核；②`risk_id` 取目的地图场景风险（营地 `field`、山海城 `safe`），样例与夹具照此；③扣费分录改用去向分类 `SINK`、子类 `SERVICE_FEE`（迁移 00025，`wallet.SourceSink`、`wallet.SinkServiceFee`，`persist/README.md`§8.8），以后的 NPC 服务费照用，不改 proto；④领域事件 `transport.trip.completed`（DOMAIN，`telemetry/events.yaml`）在传送提交后发，重放不发；补偿回滚的那条由世界发（`compensated = true`，`A.md` 他方请求）；⑤`npc/shops` 的 TRANSPORT 服务必填非空 `route_ids`（其他类型不得有，绑定时查路线存在），`Lister.Destinations` 改按服务 ID 列、按 `route_ids` 顺序，不回退成全部路线；正式服务行 D06 录（`D.md` 他方请求）。ISS-281：没有世界地图远程入口（`npc_entity_id = 0` 世界侧拒绝，A.md 已改口径）；驿站 NPC 与界碑实体都按 TRANSPORT 服务建模；列表照列未激活路线只做标记（`TestDestinationsKeepUndiscoveredRoutes`）；回山海城固定费用单独一行（样例 `route_qq_city`）

- [x] **P2-B13 任务状态机与目标进度**（M；依赖 P2-B04、P2-S04）
  - 依据：`02_requirements/14`§3、§4、§5、§14、§15；`05_technology/02`§10；`06_data/03`§7 的任务事件；`06_data/04`§9.1；FR-QUEST-001
  - 测试先行：
    - [x] 状态只走技术合同§10 列出的边：`HIDDEN → TRIGGERABLE → AVAILABLE → ACTIVE → COMPLETABLE → REWARDING → COMPLETED`，以及放弃、失败、版本冻结各分支；其他迁移被拒
    - [x] 接取时固化任务版本、目标版本、奖励版本；配置热更后进行中的任务目标数量不变
    - [x] 目标类型本阶段实现：击败、交互、探索、机制、对话选择、收集；其余类型在配置里出现时加载失败并提示“本阶段未实现”
    - [x] 进度只由服务端领域事件推进；同一根事件对同一目标最多计一次
    - [x] 击败类目标要求取得有效奖励或贡献资格；召唤物和无奖励的怪不计
    - [x] 放弃后回到可接取，再接时进度从零开始；主线不可放弃
    - [x] 跨业务日不重置主线
    - [x] 同一任务同一角色只有一个进行中的实例；并发接取只有一个成功
    - [x] 断线重连后进度与数据库一致；对话选择未提交时恢复到未选择
    - [x] 前置图：未完成前置时任务不可见或不可接
  - 实现：
    - [x] 迁移：任务实例、目标进度
    - [x] `domain/quest`：接取、放弃、进度推进、可提交判定；订阅 P2-S04 的领域事件
    - [x] 发 `quest.instance.accepted`、`quest.objective.progressed`、`quest.instance.completed`、`quest.instance.abandoned`
  - 完成标准：测试通过；每个命令的四类测试齐全
  - 合入说明（2026-12-15，8935ed75）：迁移 00040 `quest_instances`、00041 `quest_objective_progress` 与 `quest_progress_events`（按 P2-B16 留的号），与草案的差别见 `persist/README.md`§8.10.12–§8.10.13。分工：`persist/questdb` 只读写；`domain/quest` 放状态机、配置绑定（接取时固化版本与目标过滤条件）、三个命令（QUEST_ACCEPT、QUEST_ABANDON、DIALOGUE_CHOOSE，各有成功、重复 request_id、并发、提交失败四类连库测试）、进度计数 `Apply`/`KillProgress` 与世界读的 `Book`（任务日志、NPC 可接/可交任务、记一次世界事件）。HIDDEN、TRIGGERABLE、AVAILABLE 由前置图推出、不落行；本阶段没有触发条件配置，前置全完成即 AVAILABLE。目标并行推进（`order` 只管显示）；全部完成转 COMPLETABLE。新错误码 `QUEST_ABANDON_NOT_ALLOWED`（2205，只限 MAIN）；接取须经配置的 `accept_npc_id`。协议按 ISS-309 裁决加 `DialogueView`、`DialogueLine`、`DialogueOption`、`QuestObjective.dialogue`、`NpcServiceMenu.quests`、`NpcQuestEntry`；配置 schema 加 `accept_npc_id`、`submit_npc_id`、`accept_dialogue_id`、`objectives.dialogue_id`。事件来源：击杀在结算事务内（`asset/loot` 击杀钩子改为返回事件；“无奖励”= 无灵石、无修为、无掉落，召唤物暂不存在）；收集在拾取事务内（`asset/loot` 新增拾取钩子）；对话选择是命令；发现地标在界碑激活后由世界在循环外记一次，接取时也按 `landmark_discoveries` 补计。交互、机制、进入区域目前没有世界事件源（`port.Quests.RecordQuestEvent` 已备好，接入归 A 线）。世界：进世界前读日志（读不到拒绝进入），任务命令、相关击杀与拾取提交后循环外重读，按版本只推变化的 `QuestTrackerUpdate`；`SelfState.quests` 与 NPC 菜单任务来自日志。本任务不含提交与发奖（自动交付也归 P2-B14）、MIGRATION_REQUIRED 处理、周常重置（P3）、每类任务同时进行上限与追踪数上限（配置里没有对应键）、导航点
  - 总指挥裁决（2026-12-15，B13 汇报的 8 条假设）：①目标并行推进，`order` 只管显示；②前置全部完成即 AVAILABLE，本阶段无触发配置、跳过 TRIGGERABLE；③只有 MAIN 不可放弃；④击败计数按个人判：只有对这次击杀有奖励资格的玩家计数（归属者，以后组队按规则分享的人），全员无奖励的怪（召唤物、GM 刷的怪、回位中的怪）对谁都不计——现实现按 `Attribution.Eligible` 逐人计、`Rewardless` 时全不计，与裁决一致；⑤CHOICE 选项须在该目标对白链（最多 4 屏）上；⑥接取须经配置的 `accept_npc_id`（与 ISS-309 一致）；⑦追踪上限与每类并行上限按 `02_requirements/14`§3 补，见 P2-B13b；⑧发现地标以界碑激活的 request_id 为根事件，接取时补计。MQ203 同挂苏蘅与乌伯，由 P2-B15 照 `03_content/24`§4 定接取与交付 NPC，§4 也定不了再报总指挥。NPC 与任务的对应表在 24§4（非 §3）。测试先行记录：rules.go 与持久层约束测试为先实现后补测试，其余先红后绿。

- [x] **P2-B13b 任务接取上限与追踪置顶上限**（S；依赖 P2-B13；总指挥 2026-12-15 裁决⑦）
  - 依据：`02_requirements/14`§3 的“同时追踪”一栏与表下说明（各类型可同时接取的上限；HUD 置顶追踪上限 8 条，超出的照常累计进度、只是不在 HUD 显示；地图导航目标最多 3 条）
  - 测试先行：
    - [x] 各类型同时进行的任务数达到上限时再接取被拒（错误码），放弃或完成后可再接；上限从配置读
    - [x] 进行中的任务超过置顶上限时，只有前 8 条标为置顶追踪，其余进度照常累计
  - 实现：
    - [x] 配置：任务类型的同时接取上限、HUD 置顶上限、地图导航上限（值取 14§3，不写死）
    - [x] `domain/quest` 接取校验与追踪标记
  - 合入说明（2026-12-25）：参数集 `QUEST-LIMITS-V1`（`data/config/quest/params/`）：`cap.<类型>`、`hud_pin_max`=8、`map_nav_max`=3，`BindRules` 绑定并校验；接取时同类型进行中（含可提交）数达上限即 `QUEST_NOT_AVAILABLE`（ISS-325② 起改为 `QUEST_SLOT_FULL`，结果带 `quest_slot_full`）；`QuestTrack.tracked/track_order` 按接取顺序前 8 条置顶（ISS-325）。地图导航上限只进配置，服务端暂无消费；手动置顶未做。

- [x] **P2-B13c 任务手动置顶**（S；依赖 P2-B13b、P2-B15；总指挥 2026-12-25 批准，见 README 合同变更）
  - 依据：`02_requirements/14`§3 表下说明（“玩家可手动置顶”、HUD 置顶上限 8 条）；ISS-325
  - 排序口径（ISS-326，总指挥 2026-12-25，临时）：手动置顶按玩家顺序在最前，其后引导、主线，其余按接取顺序；主线始终保留一个位置，手动置顶占满 8 个时主线挤掉最后一条手动置顶在 HUD 的位置（该条保留置顶标记，主线结束后回到 HUD）
  - 测试先行：
    - [x] 设置置顶顺序后 `QuestTrack.tracked`、`track_order` 按手动顺序给出；超过 `hud_pin_max` 的请求被拒（错误码），状态不变
    - [x] 置顶顺序按角色持久化，重登后保留；任务完成或放弃后自动移出置顶
    - [x] 只能置顶占任务栏的类型（世界事件不占任务栏，不可置顶）
    - [x] 8 个位置全被手动置顶占满时主线仍在 HUD，最后一条手动置顶让位；主线结束后它回到 HUD（ISS-326）
  - 实现：
    - [x] 协议：只增一条上行命令与必要的回执字段；迁移：按角色存置顶顺序（取下一个空号）
    - [x] `domain/quest` 置顶命令与追踪标记合并手动顺序与自动规则
  - 合入说明（2026-12-25）：协议只增：上行资产命令 `ASSET_OPERATION_QUEST_PIN_SET = 34`，载荷 `AssetCommand.quest_pin_set = 38`（`QuestPinSet.quest_ids`，任务配置 ID，即 `QuestTrack.quest_id`；服务端换成进行中的实例 ID 保存），按角色幂等；`QuestTrack.pinned = 8`（客户端据此显示置顶状态）；新错误码 `QUEST_PIN_INVALID`（2207：超过 `hud_pin_max`、重复、不是本角色进行中的任务、世界事件）。迁移 00047 `quest_pins`（一个角色一行，只存实例 ID 顺序，见 `persist/README.md`§8.10.19；`character_skill_loadouts` 草案顺延为 00048）。排序按 ISS-326 在 `domain/quest/pin.go`：手动置顶、`hud_pin_priority_type_ids`（引导、主线）、接取顺序；手动置顶占满时主线挤掉最后一条手动置顶的 HUD 位置（该条 `pinned` 仍为 true、`tracked` 为 false、名次排在主线后），主线结束后回到 HUD。完成或放弃的任务读时自动移出（实例不再进行中；重接是新实例、不带置顶）。任务日志 `Tracks` 改按名次排列；置顶行的 version 计入 `Log.Version`。世界提交后重读日志需 `world/scene` 的 `questOps` 加这条命令，已在 A.md 他方请求登记。测试先行：先红后绿（参数绑定、连库命令与排序、00047 约束）。

- [x] **P2-B14 奖励资格、发放与奖励暂存**（M；依赖 P2-B13、P2-B09）
  - 合入说明（2026-12-16，8aeb8a20）：迁移 00043 `reward_entitlements`、`pending_claims`，两份草案合成一个迁移，同一迁移给 `quest_instances` 加 `reward_snapshot`；与草案的差别见 `persist/README.md`§8.10.14–§8.10.15。分工：`persist/rewarddb` 只读写。`domain/reward` 提供：
    - QUEST_SUBMIT：COMPLETABLE→REWARDING→COMPLETED 在一个事务里完成；先建唯一资格，再消费一次；结算事件 `reward:quest:<实例>`，重试不变。修为走 realm 记账，灵石走钱包，章节材料按千分之一份的额度跨任务累计，QR-E 教学装按门派生成；本命魂、图鉴等还没有对应系统的奖励记 AWAITING_SYSTEM。
    - PENDING_CLAIM_TAKE 与 PENDING_CLAIMS 视图：背包放不下时进暂存，暂存 50 条，满额后新条目为 DELIVERING 排队，领取后按先后补入。
    - 完成即交付：任务进入 COMPLETABLE 的那次进度提交之后，由 `quest.instance.completed` 触发服务端 QUEST_SUBMIT，request_id 为 `quest-submit:<实例>`；读任务日志前再兜底一次。
  - `rules/econ` 加主线奖励包 QR-L/S/E/F 的份额公式与章节材料取整，绑定时核对配置里的修为、灵石与公式一致。协议加 `PendingClaimView.queued_count`（已登记 `published.txt`）；事件加 `quest.reward.claimed`、`quest.reward.version_fallback`。
  - 总指挥裁决（2026-12-15）：①按接取时固化的版本发奖，接取时把奖励包快照（只存生成输入）存进 `quest_instances.reward_snapshot`，提交按快照发。原来的局限是版本表只存在进程内存里，部署重启后进行中的任务都会走回退；这条遗留已由快照方案解决，内存版本表已删除。②快照里的模板到提交时已下线，该项改发当前版本同一位置的对应项（章节材料取同章节的当前材料），没有对应项就不发，绝不发不存在的模板；每项写一条审计 `quest.reward.version_fallback`。迁移前已有的行快照为 `{}`，其中带奖励包的整包按当前版本发，并写一条审计。
  - 遗留：ISS-277 的归营符补偿退还在背包满时改放暂存（暂存已落地，退还路径还没接入，见下方待办表）；暂存到期以系统邮件退回在 P5 实现，本阶段条目不过期；暂存里的货币本阶段不进暂存（`currency_id` 列始终为空），货币进暂存待后续任务。
  - 约束（ISS-278）：叠进已有堆叠时一律经 `instance.MergeIn`，发 `asset.instance.merged_in` 并带本路径的 source_type；不另写加数量的路径
  - 依据：`05_technology/02`§3 的 `PENDING_CLAIM`、§9 第二段、§10；`02_requirements/25`§1、§1.1、§1.2、§2；`02_requirements/15`§6.4、§9.1 的“奖励暂存”一行；`02_requirements/14`§6；`06_data/03`§7 的 `quest.reward.claimed`；FR-QUEST-001、FR-LOOT-003、FR-ASSET-003
  - 测试先行：
    - [x] 提交任务：先创建唯一的奖励资格，再在一个事务里消费资格并发放修为、灵石、物品；`REWARDING` 失败后只用同一任务实例 ID 和同一结算事件重试
    - [x] 同一任务奖励并发提交两次、重复提交 100 次：只发一次
    - [x] 四种主线奖励包的修为与灵石等于按公式算出的值（期望值调 `rules/econ`，并与奖励目录的节点快照表核对节点 1 到 8）
    - [x] 章节内材料额度的小数累计：整数部分到账，余数带到下一任务，章节结束向下取整
    - [x] 过渡装备：灵品表现、资质 1.00、固定一条词条、角色绑定、带进度授权标记；按门派发武器
    - [x] 任务奖励的来源分类是 `QUEST`；除灵石外全部角色绑定
    - [x] 背包满时提交任务：物品进奖励暂存，不落地、不丢失（BASE-B04、CORE-004 的“满包进入合法待领取路径”）
    - [x] 从奖励暂存领取：背包有空位时入包；重复领取只到一次
    - [x] 奖励暂存满额：新条目进入待投递队列，腾出位置后按先后补入
    - [x] 本阶段没有对应系统的奖励项（本命魂、图鉴、外观）只生成奖励资格记录，状态为“待系统上线”，不丢弃
  - 实现：
    - [x] 迁移：奖励资格、待领取条目
    - [x] `domain/reward`：资格创建与消费、奖励包展开、暂存与领取
    - [x] 发 `quest.reward.claimed`
    - [x] 文件头注释写明：暂存到期以系统邮件退回在 P5 实现，本阶段条目不过期
  - 完成标准：BASE-B04 通过；CFG-CHK-015 对本阶段奖励包通过

- [x] **P2-B15 主线第一章与新手引导的服务端部分**（M；依赖 P2-B14、P2-B07）
  - 依据：`02_requirements/14`§7、§8.1、§16；`02_requirements/25`§3 中 MQ101–MQ106 六行；`03_content/09`§1、§2；`06_data/03`§3 的教学事件；`07_qa/02`§3.1 的 CORE-002、CORE-009；FR-TUTORIAL-001、FR-QUEST-001
  - 测试先行：
    - [x] 账号首个角色进入世界：强制教学五步按顺序激活，每步的完成条件由服务端判定
    - [x] 教学怪丢失时规定时间内重生；教学掉落的门派武器是任务生成物（来源分类 `QUEST`），不经过掉落概率（重生：`scene` 的 `TestW01TutorialFoxPool`（死后恰 5 秒补刷、4950 毫秒时未补）与 `gamedata/formal/iss330_test.go` 的 `TestISS330TutorialPool`（重生窗口引用 `QUEST-TUTORIAL-V1/target_respawn_ms`）；“只为教学中角色刷”按 ISS-330 部分裁决仍是常驻点临时口径，裁决留到以后，本任务不做。武器：`domain/tutorial` 的 `TestTutorialWeaponIsQuestGeneratedWithoutDropRoll`（`QUEST/CHARACTER`、无 `kill_loot_audit` 行、一条 `TUTORIAL_REWARD` 账本）与 `drop_db_test.go` 四条，连库测试）
    - [x] 第三步背包满时武器直接进奖励暂存
    - [x] MQ101 提交时不再重复发放教学中已交付的门派武器
    - [x] 教学中断线：重连后回到当前步骤的安全检查点（CORE-002）
    - [x] 账号已有角色完成过教学：新角色可一键跳过，跳过后只发与教学等同的绑定基础装备，不发额外资源（CORE-009）
    - [x] 重看教学不重复发放任何奖励（CORE-009）
    - [x] 节点解锁后的可跳过教学本阶段有三项：精英预警（随 MQ105）、属性比较、锁定；每项可跳过、可重看
    - [x] MQ101 到 MQ106 的前置链、目标、奖励包与设计表一致；MQ106 在没有公共事件时可用“个人调查替代目标”完成，不发妖王稀有池奖励（QUEST-B02 的 MQ106 部分）（前置链、目标、奖励包：`gamedata/formal/p2d07_test.go` 的 `TestP2D07ChapterOneMatchesDesign`、`TestP2D07ReferencesAndGraph`、`TestP2D07BundlesPublishable`、`TestP2D07MQ106PersonalInvestigation`。替代目标：`domain/quest` 的 `TestBindRulesReadsTheAlternativeObjectives`、`TestBindRulesRefusesAnAlternativeWithRareRewardsOrMixedObjectives`，`gamedata/formal/b15_test.go` 的 `TestB15MQ106CompletesByThePersonalInvestigation`（正式配置下 MQ106 绑定为 `EVT_QH_FOX_KING` 的个人调查，三个交互目标即可完成）；交互事件源由 P2-S07e 提供（`world` 的 `TestInteractRecordsTheQuestFact`）；端到端 `cmd/shj-gameserver` 的 `TestP2S07eChapterOneOnDevStores` 走三处月祠残影完成并提交 MQ106，本任务加断言提交不发任何装备，连库测试）
    - [x] MQ104 本阶段只有对话与状态推进，本命魂奖励记为待发资格（P2-D07 数据：唯一目标是白砚的对话选择，奖励包只有 QR-L 资源与 NATAL_SOUL 资格；提交时记 AWAITING_SYSTEM 由 B14 的测试覆盖；`gamedata/formal/p2d07_test.go` 绑定真实数据核对）
    - [x] 自动校验：任务前置图无环、每条任务有可达入口、目标引用的地图、NPC、怪物都存在
  - 实现：
    - [x] `domain/tutorial`：教学步骤状态（按账号记录是否完成过）、跳过、重看
    - [x] 主线第一章的服务端触发器与替代目标（触发器：第一章六节都是 NPC 接取，世界事实（交互、普通地标发现、躲开重击、击杀结算、对话选择）由 P2-S07e 接入任务域；替代目标：`domain/quest/alternative.go` 读 `objectives.alternative_for`，整条任务的目标都是同一事件的个人调查时记 `Quest.AlternativeFor`，按普通任务接取、推进、提交，不等事件；奖励包 `rare_asset_count` 必须显式为 0，否则绑定失败（不发稀有池）；替代目标与普通目标混搭或两个事件混搭也拒绝绑定（二选一目标组未实现，ISS-333④））
    - [x] 发 `tutorial.step.started`、`tutorial.step.completed`、`tutorial.step.skipped`
  - 完成标准：CORE-002、CORE-009 通过；QUEST-B02 的 MQ106 部分通过
  - 剩余三项合入说明（b/P2-B15-rest，2026-12-29）：测试先行项与实现项全勾，只差开发机：CORE-002、CORE-009 与 QUEST-B02 的 MQ106 部分依赖的连库测试（`domain/tutorial` 的 `service_db_test.go`、`drop_db_test.go`，`cmd/shj-gameserver` 的 `TestP2S07eChapterOneOnDevStores`）在开发机库恢复后复跑，并在开发机走一遍第一章冒烟，通过后勾任务。
  - 对账 2026-12-29：剩余三项。教学怪重生：ISS-330 的常驻教学点仍是临时做法；MQ106 个人调查替代目标与“主线第一章的服务端触发器与替代目标”：`objectives.alternative_for` 只在配置与 `gamedata/formal/p2d07_test.go` 里，服务端没有读取它的代码（P2-S07e 已给交互事件源，替代目标本身未实现）
  - 合入说明（b/P2-B15，未勾的三项与一个半项见下）：
    - 教学状态按角色存 `tutorial_progress`（迁移 00046，persist README §8.10.16；迁移时现存角色补一行强制教学已完成），账号级“完成过”= 本账号任一角色 `completed_at` 非空。配置 `quest/tutorial_flows`、`quest/tutorial_steps`（schema 加目标怪、NPC、面板动作、交付奖励包字段与条件）、参数集 `QUEST-TUTORIAL-V1`（3 分钟上限、5 秒重生、3 m 区域，14§7.2）、奖励包 `bundle_tutorial_weapon`（MQ101 同款 QR-E 门派武器，绑定，`first_only`）。
    - 第三步的武器走新的服务端资产命令 `TUTORIAL_GRANT`（协议只增：`ASSET_OPERATION_TUTORIAL_GRANT = 33`、`TutorialGrant`），一键跳过走已有的 `TUTORIAL_SKIP`；两者都经 `reward.Granter` 发 `TUTORIAL` 来源的奖励资格（来源分类 `QUEST`、账本 `TUTORIAL_REWARD`），一个角色只交付一次（`grant_request_id`），重看不发。MQ101 的 `first_only` 门派武器在角色已持有或教学已交付同槽装备时跳过。
    - 世界侧：进世界前读教学（读不到照常进入、完整 HUD），`SelfState.tutorial` 与 `TutorialStepUpdate` 按版本推送；循环只上报当前步等待的事实（进入标记圈、合法击杀及是否非普攻技能命中、穿戴成功、打开步骤 NPC 菜单、物品对比、锁定），判定在 `domain/tutorial`；`TutorialSkipItem`、`TutorialReplay`、`TutorialHelpRequest` 在循环外处理并以原 request_id 回 `TutorialCommandReceipt` 或 `TutorialHelpList`（没接教学的场景仍回 NOT_IMPLEMENTED）。
    - 未完成：“教学怪丢失 5 秒重生”缺教学专用刷怪点（ISS-330，参数已绑定）；MQ101–MQ106 的任务、目标、对白与奖励包数据、MQ106 个人调查替代目标、MQ104 本命魂待发资格都要等 P2-D07 录入主线第一章数据（`data/config/quest` 目前没有任务行），B15 已备好的是校验与 MQ101 不重复发放。ISS-327（出生点界碑标记）、ISS-329（重击躲避事件源）、ISS-331（教学武器的地面掉落呈现）为临时做法。
    - 测试先行记录：domain/tutorial、world 与 scene 的教学测试、quest 的前置环与入口校验、persist 约束测试、协议合同测试均先红后绿；MQ101 不重复发放另做了变异验证（去掉判定后该测试失败）。
  - ISS-330 教学狐灵点（b/ISS-330，总指挥 2026-12-25 提前做）：w01 加教学专用刷怪圆 `sp_qh_tut_fox` (31,4.5) r2 与标记 `lm_qh_tut_fox` (31,8)；
    `world/spawn_groups.qingqiu_tutorial` 常驻 4 只 `m101_tut`，死后固定 5 秒补刷（`QUEST-TUTORIAL-V1/target_respawn_ms` 从此有消费方）；
    `m101_tut` 是 m101 的教学变体（咬击 `n01_bite_m101_tut` 系数 1500，掉落档案 `tutorial` 不出装备、兽魂、材料、修为）；第 2、4 步只计 `m101_tut`、
    世界高亮指向 `lm_qh_tut_fox`。“教学怪丢失时规定时间内重生”一项的重生部分由此有了刷怪点（`scene` 的 `TestW01TutorialFoxPool`），
    但 14§7.2 的“只为教学中角色刷”仍是临时做法（常驻点，见 ISS-330），该测试先行项保持未勾。文案键见 `docs/tasks/P2/iss330-copy-keys.md`。
  - 复跑 2026-12-30（开发机库，-race）：domain/tutorial、domain/reward 全过，`cmd/shj-gameserver` TestP2S07eChapterOneOnDevStores 通过，0 跳过。剩 MQ103–MQ106 开发机冒烟与 e2e 第 20 步一键跳过的实机记录：不用 GM 的部分用 e2e 账号跑，要 GM 设境界节点的部分等 GM 钥匙（总指挥 2026-12-30）
  - 冒烟 2026-12-30（开发机构建 b760a25b）：`shj-bot chapter1 -potion-first` 用机器人账号池新号新角色，从出生走完强制教学（0:54）与 MQ101–MQ106（共 81:40），三处境界门槛（节点 2、3、4）都是刷怪自然到达，没用 GM；暂停 0、熔断 0，死亡 4 次（门槛期被 m101、m104、m106 打死）；喝药、补货、休息冒烟 ✓；MQ106 走个人调查替代目标（int_qh_mq106_3）交付。MQ103–MQ106 冒烟通过，境界门槛不需要 GM 设节点。剩 e2e 第 20 步一键跳过的实机记录（前端在跑）
  - 完成 2026-12-30：前端在开发机构建 d4f725a4 上实跑 e2e 第 20 步（`e2e/p2/6-playtest-roster.spec.ts`，新注册 e2e 号）：一键跳过教学后背包多 1 件门派武器月痕青锋、钱包不变、落在 (24,25)，通过；截图在前端会话 scratchpad 的 `live/s20/20-after-skip-bag-1920x1080.png`（本地，不进 git；背包 1/60）。主框勾。同一脚本后半段删除恢复一步因期望写死未过（前端用例问题，p2-roster 号的第二个角色停在回收期），不影响本任务

- [x] **P2-B16 角色删除与恢复、设置存储**（M；依赖 P2-B05）
  - 依据：`02_requirements/15`§3.3、§12.1 末段、§15 的 `settings`；`04_ux/02`§4.1 的 UI-ROLE-003、§4.9 的 UI-SET-001；`06_data/03`§9 的 `accessibility.setting.changed`；FR-ROLE-002、FR-SET-001
  - 测试先行：
    - [x] 删除要求输入角色名并再次认证；任一不符被拒
    - [x] 删除后进入 7 日回收期：角色不可登录，资产保持原状态，角色卡显示倒计时
    - [x] 回收期内恢复到原槽位；原槽位被占时要求先释放一个槽位
    - [x] 每账号 30 日内最多发起 3 次删除，第 4 次被拒
    - [x] 回收期满后永久删除：角色名继续保留规定天数；实例与账本按 ID 保留可查
    - [x] 删除、恢复、永久删除三条路径都不重新发放账号级的一次性内容（教学完成标记不重置）；删除不能把角色绑定资产转到其他角色（BASE-B02）
    - [x] 恢复不产生 `character.creation.completed`
    - [x] 设置分账号同步与设备本地两类：账号类写服务端，另一设备登录读到相同值；设备类不上传
    - [x] 设置键与取值范围按登记表校验；危险预警、敌我关系、风险等级相关的键不存在“完全关闭”的取值
    - [x] 设置带结构版本；读到旧版本时迁移到新版本
    - [x] 快捷栏布局按角色存服务端（总指挥 2026-12-15 合同变更）：另一设备读到同样的布局；栏数、每栏格数超出配置被拒；技能 ID、物品模板 ID 不在配置里或技能不属于本门派被拒；期望版本不符被拒（并发写）；带结构版本，旧版本读时迁移
  - 实现：
    - [x] 迁移：角色生命周期字段、设置
    - [x] `account`：删除、恢复、到期永久删除任务
    - [x] `domain/settings`：读写与校验；设置提交时发 `accessibility.setting.changed`（仅可访问性相关的键）
    - [x] 文件头注释写明：改名、账号注销、宗主与悬赏等删除前置条件在后续阶段补
  - 完成标准：BASE-B02 通过；试玩清单“删除并恢复角色”“设置跨设备”两步可完成
  - 合入说明（2026-12-15）：
    - 迁移 00039 一个文件：占槽唯一索引改为 ACTIVE 与 PENDING_DELETE 都占槽（DEC-2026-159⑦）；`character_deletions`、`account_settings`、`settings`、`character_hotbars`；两张请求结果表的 `operation` 加 `HOTBAR_WRITE`。B13 的 00040、00041 不受影响；`persist/README.md` §8.2 记了顺延。
    - 配置：新表 `account/deletion`（回收 7 天、30 天 3 次、名字保留 30 天；清理任务节奏 `purge_sweep_ms`、`purge_batch_count` 是占位）；`ACCOUNT-SESSION-V1` 加 `reverify.ttl_ms`（占位 120000）；`ux/settings` 只登记账号类 9 项，除 `auto_attack` 外默认值都是占位；`ux/hotbar` 2 栏 × 10 格，每栏格数是占位。占位都见 ISS-310。schema 加 `never_off`、`accessibility`，CFG-X-SETTINGS 核对 never_off 项的默认值与值域不含“关”。
    - 删除：
      - 接通 account.proto 的五个接口。`ReverifyIdentity` 校验密码，受登录限流约束，失败计入失败窗口。令牌一次性，绑定会话版本、用途和角色，存 Redis `reverify:<h>`，只存哈希。
      - 删除时先查名称、在线、次数，再取令牌，所以前三项不符不消耗令牌。
      - 次数在锁住账号行后计数。
      - 回收期中的角色仍在 `ListCharacters` 里，选角回 `CHARACTER_PENDING_DELETE`。
      - 恢复回原槽位；槽位号已不小于配置的槽位数时 `RESTORE_NO_SLOT`。
    - 永久删除：`RunPurge` 按 `purge_sweep_ms` 跑，`purge_at` 一到就改为 `PURGED`。名字的 `release_at` 设为执行时刻加 30 天，到期删名字行。角色行、实例、账本都不动。
    - 设置：`SETTINGS_WRITE` 是账号级命令，加账号锁；期望版本 `settings` 可选。设备类键服务端不登记，写入回 `SETTINGS_KEY_UNKNOWN`。视图按登记顺序列出全部账号项，没写过的补默认值。可访问性项值变了才发事件，本阶段登记表里还没有可访问性项。
    - 快捷栏：`HOTBAR_WRITE` 是角色级命令，整份替换。不带期望版本按 0 处理。门派外的技能和无门派技能（兽魂神通）都被拒。资产视图加 `HOTBAR` 种类。这个命令不发事件：事件目录里没有，`tx.Handler` 新增 `NoEvents` 声明。
    - BASE-B02 按全部资产表行数前后不变核对。教学完成标记表随 P2-B15 落地，本任务不涉及。
    - 删除前置条件（宗主、悬赏、灵脉战名单、市场托管、改名与注销）列在 `account/lifecycle.go` 文件头，后续阶段补。

- [x] **P2-B17 账号级测试标记与交易类入口拒绝规则**（S；依赖 P2-S00、P2-S03；**必须排在本阶段任何资产流转功能之前完成：P2-B01、P2-B02 依赖本任务，GM 发放与机器人入账也不得早于它**）
  - 说明（DEC-2026-163③）：迁移 00007（`accounts.is_test` 与 `bot_` 回填）已由 P2-S03 代为落地（af1134cf），本任务只补 `IsTestAccount` 读取接口、注册时 `bot_` 保留前缀拒绝与其余测试，不再写迁移。
  - 合入说明（2026-12-02）：勾掉表示本线可做的部分已完成；“GM 接口置位与清除”待 D 线（`D.md` 他方请求），“登录与进入世界带 `is_test`”待 A 线给 `port.Profile` 加字段（`A.md` 他方请求），两项各自补测试后再勾。“开发机上已有的 `bot_` 账号查库全部为测试账号”须开发机库先执行到 00007（随下次部署），本次未查开发机业务库
  - 依据：DEC-2026-151①（`00_governance/03`）；`AGENTS.md`§4“产品红线”末条；`05_technology/02`§3、§14 末段；`02_requirements/11`§3、§7.1；`06_data/03`§2 的 `source_class`；P1-B 他方请求中 2026-12-01 D 线（P1-D09）一条；FR-ASSET-003
  - 测试先行：
    - [x] `persist/migrations`：迁移从 P1 的库前向执行成功；`accounts.is_test` 默认假、非空；已有账号中用户名带 `bot_` 前缀的在迁移里标为真，其余不动；迁移可重复执行不报错
      - 默认、非空、回填、重复执行由 P2-S03 的 `TestAccountsIsTestBackfill` 覆盖；“从 P1 的库前向执行”由 P2-B01 的 `TestMigrationsForwardFromP1` 覆盖（P1 库里的 `bot_` 账号前向后为测试账号）
    - [ ] `account`：`is_test` 只能由运营口令下的 GM 接口或机器人注册路径置位，玩家注册与登录路径不能写它；置位与清除都写审计日志
      - 进度（P2-B17 合入时）：机器人建号路径 `ProvisionBot` 建号即置 `is_test` 并写审计日志、玩家注册恒写假（`account/testmark_test.go`）；GM 接口置位与清除在 D 线他方请求（下表 2026-12-02 一条），接上后由 D 线补测试再勾本项
    - [x] 玩家注册：用户名使用保留前缀 `bot_`（大小写不敏感）被名称校验拒绝并返回错误码；机器人走 GM 批量建号的路径不受影响，仍可建 `bot_` 账号并置 `is_test`
    - [x] 登录与进入世界：`is_test` 随会话与票据带到网关连接与 `port.Profile`，账号事件与世界埋点据此置测试来源（承接 P1-B 他方请求中 D 线一条）
      - 落地（2026-12-10，91115896，总指挥口径）：不经票据，网关进入世界时经 `eligibility.TestAccounts`（`accountdb.Store.IsTestAccount`）读出填进 `port.Profile.IsTest`；账号不存在（`account.ErrNotFound`）按角色不存在拒绝进入，读库失败 UNAVAILABLE。世界侧：实体 `Profile.TestAccount` 随换图携带，施法、伤害、治疗、效果、安全审计、进出世界、补偿传送 `transport.trip.completed`、退还审计都置 `TestMarked`。测试 `gateway/enter_istest_test.go`、`enter_istest_integration_test.go`（连开发机库）、`world/testaccount_test.go`、`world/scene/testaccount_test.go`。账号事件（account 包）的测试来源不在本项
      - 未做（P2-B17 合入时）：`port.Profile` 在 A 线目录，已在 `A.md` 他方请求登记加 `IsTest` 字段；字段落地后 B 线在会话、票据与网关进入世界路径经 `IsTestAccount` 填入并补本项测试（随首个用到测试来源埋点的 B 线任务做）
    - [x] `asset/eligibility`：输入含“所有者账号是否测试账号”，测试账号名下的任何实例判为不可交易，返回独立原因码 `TEST_ACCOUNT`，与实例来源分类 `GM`、`TEST` 的原因码可区分；两种条件任一成立即拒绝
    - [x] 对手方规则：测试账号与非测试账号之间不能成交、不能直接交易、不能互发带附件或灵石的邮件；双方都是测试账号时同样拒绝（市场、交易、邮件对测试账号一律拒绝，不分对手）
    - [x] 规则表格测试：账号测试标记（真、假）× 实例来源（自然、GM、TEST）× 入口（市场挂单、市场购买、直接交易放入、邮件附件）全枚举，只有“非测试账号 × 非测试来源”放行
  - 实现：
    - [x] 迁移：`accounts.is_test` 列（非空、默认假）与 `bot_` 前缀回填；迁移编号由 P2-S03 分配，排在 P2 所有资产表迁移之前
    - [x] `account`：读取接口 `IsTestAccount(accountID)`，供 `asset/eligibility`、`domain/market`、`domain/trade`、`domain/mail` 只通过它读取，不各自查表；`bot_` 前缀判定只存在于迁移回填与机器人注册路径，运行期不再按用户名前缀判断
      - 落地：接口 `eligibility.TestAccounts` 定义在使用方（`asset/eligibility`），实现是 `persist/accountdb.Store.IsTestAccount`（全仓唯一读 `is_test` 的查询；账号不存在回 `account.ErrNotFound`，不当作“非测试”）；`account.Account.IsTest` 只在建号时写
    - [x] 名称校验把 `bot_` 列为玩家注册的保留前缀（大小写不敏感），只有 GM 批量建号路径可用。理由：防止回填时把真实玩家误标为测试账号；回填之后新注册的玩家也不可能带该前缀
      - 错误码：起初暂用 `ACCOUNT_NAME_TAKEN`，ISS-227 裁决后改为专用码 `ACCOUNT_NAME_RESERVED`（字段 `account_name`，2026-12-02 已落地）
    - [x] 归属约定：本任务（B 线 `account` 与 `persist`）负责字段、读取接口和原因码；市场、直接交易、邮件三处的拒绝规则调用点分别落在 P5-B02、P5-B03、P5-B04、P5-B07、P5-B12、P5-B13，本阶段只在 `asset/eligibility` 放好判定函数与测试，不实现这些功能
    - [x] 错误码 `TEST_ACCOUNT` 登记到 P2-S01 的错误码清单，注明“资产不变化”，文案键进客户端文案表
    - [x] 他方请求：向 D 线登记“机器人注册路径置 `is_test`、GM 接口置位与清除”（D 线 `gmapi`）
      - 机器人注册路径实际走 B 线 `account.ProvisionBot`（GM 批量建号经它建号），已在本任务置位；D 线只剩 GM 置位与清除接口
  - 完成标准：上述测试通过；P2-B01、P2-B02 的依赖里有本任务；开发机上已有的 `bot_` 账号查库全部为测试账号；代码检索“测试账号”判定只有 `IsTestAccount` 一处读取


- [x] **P2-B18 区服列表、公告与注册协议确认**（S；依赖 P2-S01；用户决定 2026-12-02，`docs/tasks/UI_QUALITY_BAR.md` 登录与注册两行）
  - 依据：`docs/tasks/UI_QUALITY_BAR.md`（登录页区服选择与公告栏、注册页协议勾选）；`02_requirements/15` 账号与登录相关节；DEC-2026-117（健康接口不暴露依赖细节）
  - 测试先行：
    - [x] 区服列表接口（登录前可读、无需会话）：每个区服返回 ID、名称文案键、状态（正常、繁忙、维护、新服）、是否推荐、玩家所在角色数（登录后才带）；状态与推荐来自配置，不写死
      - 落地：`AccountService/ListServers`（`api/portal_test.go`、`account/servers_test.go`）；带有效会话时 `character_counts_included = true`，角色数记在配置 `current: true` 的区服上（角色不记所属区服，ISS-341②）；令牌缺失或无效时照常返回、不带角色数
    - [x] 公告接口（登录前可读）：按生效与过期时间（绝对时间戳）筛选，返回标题键或标题、正文、发布时间、优先级；GM 可增删改并写审计
      - 落地：`AccountService/ListAnnouncements`（`domain/announce/board_test.go`、`api/portal_test.go`）；GM `PutAnnouncement`（新建或带 `expected_version` 修改）、`DeleteAnnouncement`（撤回，记录保留，`08_operations/02`§11 不删除已发送历史）、`ListGmAnnouncements`（`gmapi/announce_test.go`），每次写记 `ops.action.executed` 带前后内容摘要
    - [x] 注册必须带已接受的协议版本号；版本与当前不符或缺失即拒绝（错误码，资产不变）；账号记录接受的版本与时间
      - 落地：`RegisterRequest.agreement_version = 6`，错误码 `ACCOUNT_AGREEMENT_REQUIRED = 2036`（字段 `agreement_version`，不建账号）；`account/agreement_test.go`、`persist/accountdb/agreement_test.go`
    - [x] 限流与输入校验沿用账号接口的现有规则
      - 落地：注册先过三维限流再校验协议（`TestRegisterRateLimitBeforeAgreement`）；三个登录前读接口与账号接口同一入口：只收 POST、protojson 拒未知字段、请求体上限（`TestPortalInputChecks`）；读接口只读内存与配置，不查库
  - 实现：
    - [x] 区服与公告的配置表与 Schema（P2 只有一个区服时也走列表）、读接口与 GM 写接口
      - 配置：`liveops/servers`（新表）、`liveops/announcement`（骨架补字段）、`compliance/user_agreement`（新表），字段为草案（ISS-341①）
    - [x] 协议版本参数与注册校验、迁移（账号表加协议版本与接受时间，取下一个空号）
      - 迁移 00051 `accounts` 协议两列、00052 `announcements`（GM 公告）；`character_skill_loadouts` 草案顺延 00053（`persist/README.md`§8.2、§8.17、§8.18）
    - [x] 协议增量只增不改；字段号登记 `docs/tasks/P2/C.md` 他方请求；新错误码的文案键先请前端补
      - `published.txt` 只增（`protocontract` 合同测试）；账号金样例 `RegisterRequest/full` 加 `agreement_version`，前端字段表 `account-json.ts` 同步加一项（否则前端金样例对照不过）
  - 完成标准：测试通过；登录前接口不泄露内部地址与依赖细节；前端可据此做区服选择、公告栏与协议勾选

### 青丘支线事件源（ISS-343，总指挥 2026-12-26 裁定提前到 P2：三道门槛期要有事可做）

> 排期：两条都排在随机流核对（另一路登记的 ISS-345 起的那项核对任务）之后。世界侧来源见 `A.md` P2-A18–A21，分类见 ISSUES.md ISS-343。

- [x] **P2-B19 门派视角解释句与“听取本门派一句”目标**（S；依赖随机流核对、P2-B13；SQ106 用，以后 SQ206/306/406/506 同用）
  - 依据：`03_content/11`§7.2（V01 青冥、V02 镇岳、V03 百草、V04 万灵，默认只向玩家显示本门派一句，其余三句在任务日志查看，不设选择键）；`03_content/08`§1、§2 SQ106；`02_requirements/14`§5 对话选择行
  - 测试先行：
    - [x] `domain/quest`：对话屏配置了门派解释时，下发给玩家的是本门派那一句（按角色 `class_id` 取 V01–V04），不是四句；四个门派的角色各取到自己的一句
    - [x] “听取本门派一句”目标：玩家确认该屏后计进度（复用 CHOICE 的根事件去重，选项 ID 固定），任何门派都能完成，完成不授予技能、不改战力
    - [x] 任务日志能读到全部四句（文案键列表），只读
    - [x] 配置缺任一门派的解释键时加载失败（`03_content/11`§7.1 末段：缺键不得发布）
  - 完成标准：测试通过；`make data-check` 对缺 V 键的门派视角支线报错
  - 完成（2026-12-28，机制与样例；SQ106 由 D 线录入）：`quest/dialogue_refs` 加可选 `faction_views`（每项 `class_id`→`class/classes`、`speaker_npc_id`、`text_key`，按 V01 青冥、V02 镇岳、V03 百草、V04 万灵顺序）。配了它的屏是门派视角屏：任务追踪（`QuestObjective.dialogue`）与 NPC 菜单（`NpcQuestEntry.dialogue`，接取、交付、进行中三处）都按角色 `characters.class_id` 只下发本门派那一句（该行的 `speaker_npc_id`、`text_key` 换成门派行走与 V 键，`DialogueLine.faction_class_id` 标出门派）；行自身的 `speaker_npc_id` 仍决定挂在哪个 NPC 的菜单上。本屏 `choices` 恰好一个确认选项（`affects_outcome` false），“听取本门派一句”就是列出这个 option_id 的 CHOICE 目标，沿用 DIALOGUE_CHOOSE 与根事件去重，任何门派都能完成，不授予技能、不改战力。任务日志：CHOICE 目标带 `QuestObjective.faction_views`（全部各句，只读，不是选项）。任务域绑定与 data-check `CFG-X-FACTION-VIEW` 都拒绝缺某个职业、同一职业两句、不是单个确认选项的门派视角屏。协议只增：`DialogueLine.faction_class_id = 8`、`QuestObjective.faction_views = 13`、新消息 `FactionViewLine`（字段见 `C.md` 他方请求）。新文案键 `loc.dialogue.<任务>.v01`–`v04`（如 `loc.dialogue.sq106.v01`，对应 `D_SQ106_V01`），录入时请前端补文本。门派视角以“传讯”出现、不必走到 NPC 跟前的发起方式设计没写，暂挂在行自身的 NPC 菜单上（见报告）

- [x] **P2-B20 地标前置与进入地标触发的自动接取**（S；依赖随机流核对、P2-B13；SQ104 的“发现狐火林”前置、SQ107 的断尾石自动触发用）
  - 依据：`03_content/08`§2 SQ104（接取前置：发现狐火林）、SQ107（断尾石自动触发，前置 MQ103）；`02_requirements/14`§4 任务状态机、§5 探索行（进入区域或发现地标）
  - 测试先行：
    - [x] `domain/quest`：任务配置接取触发为某地标（或区域）时，满足前置的角色发现或进入它即在同一事务里接取（请求号由角色与任务派生，重复触发不重复接取）；前置未满足不接取，满足后再次进入才接取
    - [x] 同类任务上限已满时不接取（不报错给玩家），留到下一次进入
    - [x] 地标前置：任务配置“需已发现某地标”时，未发现的角色在 NPC 菜单看不到、接取被拒（已有拒绝码），发现后可接；读的是角色永久发现记录（`02_requirements/14`§5 探索行，跨线读取）
  - 实现：
    - [x] 世界侧的地标发现与区域进入事实已有（P2-B13 他方请求那一行的探索部分），本任务只加接取触发
  - 完成标准：测试通过；开发机 w01 完成 MQ103 后走到断尾石自动接到 SQ107
  - 完成 2026-12-30：`domain/quest` 连库测试全部通过（开发机库，80 项通过、0 跳过，含 B20 的 8 项触发与前置用例：TestEnteringTheTriggerLandmarkAcceptsOnce、TestTriggerWaitsForThePrerequisites、TestTriggerAtTheCapWaitsForTheNextEntry、TestAbandonedTriggeredQuestIsAcceptedAgainOnEntry、TestPlayerCannotAcceptATriggeredQuest、TestEnteringTheTriggerRegionAccepts、TestLandmarkPrerequisiteGatesTheMenuAndTheAccept、TestTriggerWithoutTheDiscoveryAcceptsNothing）。实机：开发机构建 178c41c0（含 77d7ca8a 与 e7cecb1c）上 `shj-bot chapter1 -potion-first` 机器人在 MQ103 完成后走进断尾石，无 NPC 自动接到 SQ107（25:36 接取、25:47 完成），见 `docs/reports/chapter1-sidequests-2026-12-28.md`；SQ104 的“发现狐火林”前置同次通过
  - 对账 2026-12-29：子项全勾（77d7ca8a；A 线“每次走进都报”已由 e7cecb1c 完成，P2-D18 已录 SQ107）。只差两件：`domain/quest` 的 B20 行为测试都是连库测试，开发机库停，本次只跑了离线的绑定测试（`TestBindRulesReadsLandmarkPrerequisitesAndTriggers`、`TestBindRefusesBadAcceptTriggers`）；开发机 w01 上完成 MQ103 后到断尾石自动接 SQ107 的实机核对
  - 机制已合（2026-12-27，开发机验收待 P2-D18 录 SQ107 与 A 线“每次走进都报”）：配置 `quests.prerequisite_landmark_ids`（可选，指向 `world/landmarks`；未全部发现时任务为 HIDDEN：NPC 菜单不列、QUEST_ACCEPT 回 `QUEST_NOT_AVAILABLE`；读 `landmark_discoveries`）与 `accept_trigger_landmark_id`、`accept_trigger_region_id`（可选、最多一个，有触发的任务不配 `accept_npc_id`，`accept_sources` 写 `LANDMARK_ENTER`/`REGION_ENTER`；绑定与 data-check `CFG-X-QUEST-TRIGGER` 都拒绝两个触发或触发加 NPC）。有触发的任务前置满足后为 TRIGGERABLE（玩家自己的 QUEST_ACCEPT 回 `QUEST_NOT_AVAILABLE`）。`quest.Book.Record` 收到 `VISIT_LANDMARK`/`VISIT_REGION` 时先读出可触发的任务，再以服务端组装的 QUEST_ACCEPT（载荷 `QuestAccept`，没有客户端 body）接取，请求号 `quest-auto:<角色>:<任务>:<第几次接取>`；一个事务里 TRIGGERABLE → AVAILABLE → ACTIVE 并按已发现地标预填（触发它的地标当场计数）；地标触发要求发现已提交。接不了（前置、同类上限、境界节点）回 FAILED_RETRYABLE、什么也不存，下一次进入再试；放弃后再进入是新的一次接取。协议与迁移无改动。世界侧同一次在图上对同一地标只报一次，登 `A.md` 他方请求（2026-12-27）；区域进入的世界来源仍待 P2-B13 那一行

- [x] **P2-B21 任务目标前置（目标之间按顺序放行）**（S；依赖 P2-B13；排在 P2-A18 之后；总指挥 2026-12-26：SQ103 与以后的支线都用）
  - 依据：`02_requirements/14`§4 任务状态机、§9 目标类型；`03_content/08`§2 SQ103（信纸三处 → 月祠界碑 → 回执）；ISS-343
  - 测试先行：
    - [x] `domain/quest`：目标可配前置目标（同一任务内的目标 ID 列表）；前置未全部完成时，后面的目标不计数（击杀、交互、选择等事件到达也不推进），前置完成后才开始计数，之前的事件不补算
    - [x] 追踪下发：每个目标直接带上它的前置目标 objective_id 列表（前端要求，非线性任务不能靠顺序推断；客户端据此取文案键显示“先完成：xxx”），并带锁定状态（或不下发，二选一按设计，设计没写时取“下发并标锁定”，登 ISSUES），客户端只读服务端状态，不自己判断
    - [x] 配置校验：前置目标必须属于同一任务、不能成环、不能引用自己；没配前置的任务行为与现在完全一致（回归）
    - [x] 交互点与选择：前置未完成时点交互点回 `WORLD_INTERACT_CONDITION_UNMET`（没有等待它的目标），选择项不出现
  - 实现：
    - [x] `quest/objectives` 加前置目标字段与 Schema、数据校验规则；任务域按前置过滤“正在等待”的目标；追踪协议如需新字段，最小改动并通知前端（前端同批接）
    - [x] SQ103 配上顺序（信纸三处 → 月祠界碑 → 回执），去掉 ISS-343 里“目标暂不按顺序”的说明
  - 完成标准：测试通过；开发机 SQ103 先点界碑或先做回执无效，按顺序做完可交付
  - 完成（2026-12-26）：配置字段 `objectives.prerequisite_objective_ids`（Schema 任何类型可选），接取时随目标规格固化进 `quest_objective_progress.spec`（没配前置的规格与之前逐字相同，已接取的旧实例不追加前置，14§4）。任务域按每个实例的冻结规格算锁定集合（前置有一个未完成即锁定）：事件到达时先算锁定（同一事件完成前置不会顺带推进后面的目标），锁定的目标不计数、不写进度事件（之后同根事件仍可正常计一次），不进等待列表 `Watches`（世界交互点回 `WORLD_INTERACT_CONDITION_UNMET`，护送的 `QuestWatch.Progress` 也只来自未锁定目标），对话选择不在 NPC 菜单出现、DIALOGUE_CHOOSE 回 `QUEST_DIALOGUE_INVALID`。绑定与 data-check `CFG-X-OBJ-PREREQ` 都拒绝不在同一任务、引用自己、成环的前置。协议只增：`QuestObjective.prerequisite_objective_ids = 11`（repeated string）、`locked = 12`（bool），字段见 `C.md` 他方请求；锁定目标“下发并标锁定”登 ISS-349。SQ103：`obj_sq103_deliver` 前置信纸 3 页（不分先后），`obj_sq103_receipt` 前置界碑（两行 content_version 2）

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-02 | B 线（P2-B17，草稿，P1 门禁后生效） | 请 D 线在 `gmapi` 增加置位与清除账号 `is_test` 的接口（运营口令下，写审计），并让机器人注册路径（`shj-bot`）注册时置位；两项须在 P2-B17 合入后、任何资产发放之前接上 | 待处理 |
| 2026-12-02 | 主持人（P2-S03） | 已落地的迁移，B 线不再重写、只在其上写代码：00007 `accounts.is_test`（P2-B17 的迁移项已由 S03 完成，B17 只补 `IsTestAccount`、名称保留前缀与其余测试）、00008 `asset_requests`（P2-B03）、00009 `containers`、00010 `items`（P2-B01、B05）、00011 `wallets`、00012 `wallet_entries`（P2-B02）、00013 `kill_settlements`（P2-B06）。表结构与约束见 `server/internal/persist/README.md`§8.3–§8.9 | 已落地 |
| 2026-12-02 | 主持人（P2-S03） | 请按 `server/internal/persist/README.md`§8.2 的编号与 §8.10 的草案落地其余表：00014 `equipment_instances`、00015 `item_events`（B01）；00016 `ground_drops`、00017 `kill_loot_audit`（B06）；00018 `character_progress`、00019 `cultivation_entries`（B09）；00020 `character_skill_loadouts`（代 A 线 P2-A09）；00021 `shop_orders`、00022 `shop_purchase_counters`（B10）；00023 `buyback_entries`（B11）；00024 `landmark_discoveries`（B12）；00025 `quest_instances`、00026 `quest_objective_progress` 与 `quest_progress_events`（B13）；00027 `reward_entitlements`、00028 `pending_claims`（B14）；00029 `tutorial_progress`（B15）；00030 角色生命周期、00031 `settings`（B16）。先合入者取下一个空号并在 §8.2 顺延，不留空号；每张表的唯一约束与绝对到期列照 §8.11、§8.12，各带一条数据库层约束测试 | 待处理 |
| 2026-12-08 | A 线（P2-A01，7f32ed37） | 状态持久化：请在 `character_world_state` 加一列存状态列表（`port.CharacterState.Statuses`，类型 `port.Status`：状态 ID、来源、层数、绝对到期时刻），并在 `persist/worldstate.go` 读写。世界侧 `StateOf` 已填、`Join` 已恢复；现在不存，重登或重启会丢。首发状态按 DEC-2026-072 全是 REMOVE，眼下没有要存的，不急，随下一次动 worldstate 的任务一起做 | 已完成（c2d4e8e8）：迁移 00019 加 `statuses`、`shields`（jsonb 数组，`port.Status`、`port.Shield` 原样存取，含 A14 的持续伤害与处理器字段；绝对到期，已过期的由世界在进入时剔除），见 `persist/README.md`§5.6 |
| 2026-12-08 | A 线（P2-A14） | 位置类事务（P2-S04）：请实现世界侧接口 `world/port.Relocator`（`port/relocate.go`）：一个数据库事务内写角色当前地图与落点，目的图未到过时记“已到达”并在结果里回 `FirstArrival`，按 `RequestID` 幂等（重放返回首次结果），被拒返回带错误码的 `*port.Error`；世界在循环外调用，带超时上下文。实现后在 `cmd/shj-gameserver` 装配进 `world.Deps.Relocator`（现在为空，交接跳过事务）。同时：A01 那一行的状态列请一并存 `port.Status` 新增的持续伤害字段（`Dot`、`Ticked`、`IntervalMs`、`Handler`、`HandlerState`）和 `CharacterState.Shields`（护盾剩余量与绝对到期），否则换图保留的持续伤害与护盾在重登后丢失 | 已完成（c2d4e8e8）：`persist/relocdb` 实现并已装配；迁移 00020 `character_relocations`（幂等记录）、`character_map_arrivals`；扣费钩子 `relocdb.Fees` 留给 P2-B12；事务与世界存档的先后按最保守口径（不推进 `snapshot_at`，世界存档为最后写入者），待 ISS-273③ 裁决，见 `persist/README.md`§8.13 |
| 2026-12-08 | A 线（P2-A15） | 界碑与传送（P2-B12 实现时接上）：①界碑激活：请实现 `world/port.WaystoneActivator`（`port/waystone.go`）：一个事务内按角色永久记录界碑激活，幂等键 `RequestID`（世界按 `waystone:<角色>:<landmark_id>` 构造，同一角色同一界碑永远同一请求），重复激活不重复写、返回首次结果（`FirstActivation`）；激活的领域事件由事务提交时发（世界侧不发埋点，`telemetry/events.yaml` 里还没有对应事件名）；实现后在 `cmd/shj-gameserver` 装配进 `world.Deps.Waystones`（现在为空，世界不发起激活）。②传送：`Teleport` 资产命令由内核在一个事务里扣费并写角色当前地图与落点（落点 = 该路线 `npc/transport.spawn_id` 在目的图的出生点；可走 `relocdb.Fees`），成功结果回 SUCCESS；世界在提交后才移动角色（同图放置、跨图交接，交接不再调 `Relocator`，`MapTransferNotice` 原因 TELEPORT）。世界已在扣费前拒绝死亡、战斗、读条、交接中、路线不存在（INVALID_ARGUMENT）、目的图不在本进程（WORLD_MAP_UNAVAILABLE）与 NPC 不合法的命令；未激活界碑（TELEPORT_NOT_DISCOVERED）、余额、价格变动由内核判定。③回城与归营符落地走 `Relocator`，原因 RECALL，源图与目的图相同（P2 每个区域一张图） | 全部已完成（①③ 041aa9a7，② P2-B12：TELEPORT 资产命令在 `domain/transport`，一个事务扣费并经 `relocdb.RelocateIn` 写地图与落点；目的地列表的世界侧接线见 `A.md` 他方请求）：①`persist/landmarkdb` 实现并已装配进 `world.Deps.Waystones`；迁移 00021 `landmark_discoveries`（原 00021–00028 草案顺延一号）；同一请求重放返回首次结果（`FirstActivation = true`），同一界碑被别的请求激活过回 false、不写；`06_data/03` 没有界碑激活事件，暂不发事件，见 `persist/README.md`§8.14。③`relocdb` 已支持 RECALL 与源图等于目的图（不重复记到达）。②已随 P2-B12 完成 |
| 2026-12-09 | A 线（P2-A16 归营符） | 归营符的世界侧已接好：使用命令在读条完成时才交内核（读条中内核看不到，打断时交给内核的是带 `BAG_ITEM_NOT_USABLE` 的拒绝，不消耗），消耗提交后再走 `Relocator`（RECALL）。请 B 线：①把 `domain/inventory` `TestFormalConsumablesUseClosed` 改为归营符开放、求援烟标仍关闭（这条断言在 B 线目录，A 线不能改），随后由谁去掉 `item/item_templates` 里 `item_return_talisman` 的 `use_closed` 均可（A 线配置权限内，等测试改好）；②内核 ITEM_USE 对归营符照常扣 1 个、写账本，无须知道读条（世界只在读条完成时提交）；③求援烟标保持 `use_closed`（ISS-263⑤） | 已完成（662142e2）：测试改为归营符开放、求援烟标仍关闭，已去掉 `item_return_talisman` 的 `use_closed`；`TestReturnTalismanUse` 证明正式配置下 ITEM_USE 扣 1 个、写一条 CONSUMED 账本、重放不再扣，求援烟标仍拒绝。ISS-275① 的位置失败退还 1 张符另做 |
| 2026-12-09 | 总指挥（ISS-275① 裁决） | 归营符 ITEM_USE 已提交、位置事务失败时退还 1 张：request_id 由原请求派生、幂等，保持原绑定状态，账本记一笔退还 | 已完成（内核部分，本提交）：proto 加服务端内部操作 `ASSET_OPERATION_ITEM_USE_REFUND = 30` 与载荷 `ItemUseRefund{use_request_id}`，迁移 00022 放宽两张请求结果表的 `operation`。退还的 request_id = `refund:` + sha256(原 request_id) 十六进制前 32 位（`inventory.RefundRequestID`）。只对 `use_kind = RETURN_CAMP` 的模板生效；退还的新实例占最低空格，沿用原那一份的模板、绑定、来源（测试标记随之保留）与到期，根事件 `compensation:<原 request_id>`，账本一条 CREATED（业务类型 `ITEM_USE_REFUND`）。拒绝：原使用不存在、未成功或不是本角色的回 `ASSET_NOT_FOUND`，非 RETURN_CAMP 回 `BAG_ITEM_NOT_USABLE`，背包无空格回 `BAG_FULL`。给 A 线接世界侧：`inventory.NewRefunder(exec, clock)`，`(*Refunder).RefundChannelledUse(ctx, character, account int64, useRequestID string) (*pb.AssetCommandResult, error)`；或自己用 `inventory.NewUseRefundCommand(character, account, useRequestID, now)` 组装后交执行器。世界侧接口由 A 线在使用方定义，装配在 `cmd/shj-gameserver` |
| 2026-12-09 | 总指挥（ISS-277 裁决） | 归营符退还在背包满时：先并堆；并不进也无空格时仍回 `BAG_FULL`，记告警日志并写审计事件 `asset.refund.failed` | 已完成（本提交）：退还先并回原那一堆（还在背包里时），否则并入背包里同模板、同绑定与绑定对象、同来源分类（测试标记随之相同）、同锁定状态、同到期且未满的第一堆，再不行占最低空格新建。并入记新账本步骤 `MERGED_IN`（迁移 00023，原 00023–00037 草案顺延为 00024–00038），根事件 `compensation:<原 request_id>`，原语 `instance.MergeIn`。全满时执行器在拒绝结果存好之后写一行告警日志并发 AUDIT 事件 `asset.refund.failed`（`character_id`、`template_id`、`use_request_id`，已登记 `telemetry/events.yaml`），重放不再发；机制是新加的 `tx.Work.EmitOnRefusal`。`NewRefunder`、`RefundChannelledUse` 签名不变 |
| 2026-12-09 | B 线待办（ISS-277） | 暂存箱（pending_claims）落地后，退还并不进且无空格时改放暂存箱（ISS-277） | 待做（随 P2-B14 `pending_claims` 落地） |
| 2026-12-09 | A 线（ISS-273③ 补偿事务收尾） | `port.Relocation` 新增布尔字段 `Compensation`：世界回滚已提交交接的反向位置事务置 true（`Reason` 仍沿用原事务，TELEPORT 或 REGION_EXIT，请求号仍是原请求号加 `:rollback`），其余位置事务为 false。请 B 线：①`relocdb.Fees`（P2-B12 收费钩子）对 `Compensation=true` 的位置事务不收费；②`relocdb` 的幂等比较（`previous`）把该字段纳入内容比较（同一请求号、`Compensation` 不同按 `REQUEST_ID_REUSED`），需要时在 `character_relocations` 记下它。另：世界对结果未知（非 `*port.Error` 的错误，如超时）的位置事务会用同一请求号、同一内容重发，次数与间隔读 `ASSET-TX-V1` 的 `unknown_query_attempts_count`、`unknown_query_backoff_ms`，依赖 relocdb 现有的幂等返回首次结果 | 待处理 |
| 2026-12-16 | B 线待办（物品提示 display_stats） | `ItemInstanceView.display_stats` 现在只在资产视图装饰器（commitpool 与 GM 发放共用，7af2d3e1）里填；直接调 `assetview.ItemsByID`、不经装饰器的视图（商店回购列表、奖励视图）没有填。总指挥 2026-12-16：暂不补，做商店界面改造时一并接上 | 待做（随商店界面改造） |
