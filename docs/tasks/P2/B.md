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

- [ ] **P2-B02 钱包与账本**（M；依赖 P2-S03、P2-B17）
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

- [ ] **P2-B04 地图循环的资产网关：待处理、异步提交与恢复**（M；依赖 P2-B03、P2-S04）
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

- [ ] **P2-B05 背包：容器、建角初始资产与基础操作**（M；依赖 P2-B04）
  - 依据：`02_requirements/15`§3.1、§6.1、§6.2；`02_requirements/06`§9 炼气初期一行；`06_data/04`§10.1 的 `inventory_rules`；`07_qa/02`§3.1 的 CORE-001；FR-BAG-001、FR-ROLE-001、FR-ASSET-001
  - 测试先行：
    - [x] 建角事务里同时创建背包、角色仓库、钱包；容量读 `inventory_rules`；同一建角请求重复提交不重复创建（CORE-001 的“初始资产一次性成立”）
    - [x] P1 已有的角色首次进入时补建容器与钱包，只补一次
    - [x] 移动到指定格、交换两格、拆分（数量 1 到当前数量减 1）、合并、整理（提交一个明确的整理版本）
    - [x] 排序不改变实例本身，只更新展示序；同一输入排序结果稳定
    - [x] 锁定与解锁；锁定物不能出售、丢弃；解锁后规定时间内不能做不可逆操作（BASE-B05 在本阶段已有的入口上）（出售在 P2-B10 接入时复用同一检查）
    - [x] 使用消耗品：数量减 1，减到 0 时堆叠销毁；效果由 A 线在提交成功后施加
    - [x] 丢弃：只能逐件提交；锁定物、待处理中的实例、任务物不能丢弃
    - [ ] 背包满时任何入包命令被拒且源位置不变
    - [ ] 任务物品进独立任务容器，不占普通格
  - 实现：
    - [ ] `domain/inventory`：上述命令的处理函数；账号基础域 `inventory_rules` 的读取
    - [ ] 按账号共用一个账号仓库容器（P2-B08 使用）
  - 完成标准：测试通过；每个命令的四类测试齐全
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
    - check-cover 未过（asset/instance 76.5%、domain/inventory 32.6%，门槛 80%；main 上 0d70cb49 起已不达标，原因是 inventory 处理函数只有连库测试、离线覆盖率统计不到），经用户批准（2026-12-08）破例先部署，覆盖率紧接着修。本批最后一个提交已补 `Rearrange` 离线单测，asset/instance 回到 92.7%；domain/inventory 随后改为依赖接口、补内存单测。
    - 前端请求的两个堆叠字段（2026-12-08）：`StackView.realm_tier = 15`（item_templates.realm_tier，不分阶为 0）、`StackView.locked = 16`。锁定覆盖堆叠：15§6.2 的“锁定”列在背包操作里，不区分装备与堆叠；禁止项含“打造消耗”（材料堆叠）；§15 `item_location.lock_state` 按实例 ID，堆叠与装备同一 ID 空间。`items.locked` 本来就对所有行有效，不加迁移；ITEM_LOCK、ITEM_UNLOCK 本来就接受堆叠。拆出的新堆叠保持锁定；锁定状态不同的两堆合并回 `BAG_STACK_MISMATCH`（否则锁定数量能绕过解锁冷却）。锁定的消耗品仍可使用（15§6.2 禁止项没有“使用”）。
    - 总指挥 2026-12-08 三项裁决，已完成：
      - 新错误码 `BAG_ITEM_NOT_DISCARDABLE = 2126`：丢弃任务物（模板类别或任务容器）或 `droppable = false` 的模板时返回（15§5，ISS-264）。装备模板表没有 droppable，装备照常可丢。
      - ITEM_USE 在 P2-A16 前拒绝读条类物品与带冷却组的药品：`item/item_templates` 加 `use_closed`（schema 只允许消耗品、只写 true），归营符、求援烟标、归血散与回灵散各阶都标上；拒绝回 `BAG_ITEM_NOT_USABLE`，不扣物品、不写账本。字段放在模板行上，模板 ID 不会悬空；A.md 的 P2-A16 已记“落地时去掉”。
      - 埋点 `asset.instance.locked` / `asset.instance.unlocked`（BUSINESS，ISS-265）登记进 `telemetry/events.yaml`：instance_id、location、quantity、request_id、state_version（去重用的状态版本），unlocked 另带 unlock_cooldown_until（Unix 毫秒）。重复锁定不发。`asset.instance.created/moved/destroyed` 还没登记进 events.yaml，落盘时会被拒，另需补。
    - “背包满时入包被拒”现在覆盖拆分；取出、卸下、购买、拾取随 B08、B07、B10、B06 各自接入。任务物进任务容器随拾取与任务发放（B06、B13）接入。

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
  - 合入说明（2026-12-10，e3f1f9ec）：迁移 00027–00031（`ground_drops`、`kill_loot_audit`、提前落地的 `character_progress` 与 `cultivation_entries`、`equipment_instances.vendor_liability`），与草案的差别见 `persist/README.md`§8.10.1、§8.10.3–§8.10.6 与本阶段合同变更表。`asset/loot`：`SettleKill`（按死亡事件幂等，哈希不同置 `PlanMismatch` 保留第一份；事务前结构、哈希、来源、配置校验）、`Pickup`（服务端构造的 PICKUP 资产命令，子键 = 掉落 ID）、`Expire`、`LiveDrops`；SQL 在 `persist/lootdb`。`cmd/shj-gameserver` 装配 `lootPort`（实现 `port.KillSettler`、`port.GroundLoot`），`world.Deps` 接入由 P2-A12a 做。币种按 `eco/currencies` 的 `id`（`spirit_stone`）。连库测试在 `asset/loot`（18 条）与 `persist`（4 条约束测试）。本任务不推进境界节点（P2-B09），实例按账号的测试标记等 A13 之后（ISS-285）

- [ ] **P2-B07 穿戴、卸下与装备属性快照**（M；依赖 P2-B05）
  - 依据：`02_requirements/07`§2、§3、§6；`02_requirements/21`§1、§3；`02_requirements/05`§3.1；`06_data/03`§5 的 `asset.instance.equipped`；FR-EQP-001、FR-EQP-002；`docs/architecture/combat-and-items.md`§3、§4
  - 测试先行：
    - [ ] 战斗状态中穿戴、卸下、更换装备被拒并返回明确的错误码，资产不变；脱战后成功（DEC-2026-054）；试验场实例里不受此限制
    - [ ] 穿戴校验：门派（武器按门派，其余通用）、部位、境界节点、实例所有权、实例不在待处理或锁定的互斥状态
    - [ ] 穿戴非绑定的野外装备后仍是非绑定
    - [ ] 同部位已有装备时原子替换：旧件回背包；背包没有空位时整条命令被拒
    - [ ] 属性快照带版本号；穿、脱、再穿同一件后，面板与第一次穿上时逐项相同（不用逆运算）
    - [ ] 同一版本的快照重复送达世界循环不重复加成
    - [ ] 快照内容：装备基础属性（按实例节点读模板基础值，乘一次品阶与资质）和直接加面板属性的普通词条；套装、唯一、特殊被动本阶段不计
    - [ ] 标准灵品、资质 1.00 的整套装备在节点 1 到 8 各提供该节点攻击 50%、生命 40%、防御 50%（期望值调 `rules/item`）
    - [ ] 对比接口：给定背包里一件装备，返回与身上同部位的逐项差值，数值与实际穿戴后的变化一致（CORE-004）
    - [ ] 断线重连、配置重载后重新聚合，结果不变
  - 实现：
    - [ ] `domain/equip`：穿戴、卸下、对比；属性来源列表由 `rules/item` 生成
    - [ ] 发 `asset.instance.equipped`（带属性差的哈希）
  - 完成标准：CORE-004 的“增减属性按同一公式展示”通过；每个命令的四类测试齐全

- [ ] **P2-B08 角色仓库与账号仓库**（S；依赖 P2-B05）
  - 依据：`02_requirements/15`§7；`06_data/04`§10.1 的 `inventory_rules`；FR-WH-001、FR-ASSET-001
  - 测试先行：
    - [ ] 存取校验容量、绑定、实例版本、角色状态（容量、绑定、实例版本已通过；角色状态随 P2-B16 删除回收期接入）
    - [x] 角色绑定物只能进本角色仓库，进账号仓库被拒
    - [x] 经账号仓库转给另一个角色后，来源、绑定、词条不变（BASE-B06）
    - [x] 正在穿戴、待处理、任务占用的实例不能存入
    - [x] 两条存入命令抢最后一个空位：只有一条成功
    - [ ] 删除回收期内的角色，其角色仓库不能被其他角色访问（随 P2-B16）
  - 实现：
    - [x] `domain/warehouse`：存、取、仓库内整理（放在 `domain/inventory`，见合入说明）
  - 完成标准：BASE-B06 中角色仓库与账号仓库两条路径通过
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

- [ ] **P2-B09 修为、境界节点与突破**（M；依赖 P2-B06）
  - 依据：`02_requirements/06`§2、§5、§6、§7、§9；`02_requirements/15`§6.1、§7；`02_requirements/00`§3.3；`06_data/03`§7 的 `progress.cultivation.changed`、`progress.node.reached`；`06_data/04`§5.1；FR-REALM-001、FR-REALM-002
  - 测试先行：
    - [ ] 修为入账是分录：来源（击杀、任务）、基础量、各乘区、预算账户；本阶段各乘区为 1
    - [ ] 修为达到当前节点需求：小节点自动提升，基础属性按节点表变化；超出节点需求的修为怎样处理、圆满后的修为上限，一律按 P0 `rules/realm` 的结果，本任务不另定规则
    - [ ] 节点提升与解锁（技能槽、技能、功法试修）在同一事务生效；同一节点只到达一次
    - [ ] 炼气圆满（节点 4）修为满后不自动进入筑基，停在圆满等待突破
    - [ ] 突破命令（临时入口，受配置开关控制）：开关关闭时被拒；修为未圆满被拒；成功后进入节点 5
    - [ ] 突破成功的同一事务里：背包加 10 格、角色仓库加 20 格，各只加一次；重复提交不再加（BASE-B12）
    - [ ] 突破不依赖任何其他玩家的行为（FR-REALM-002）
    - [ ] 死亡不扣修为、不倒退境界（本阶段死亡无任何成长侧变化）
    - [ ] 节点阈值配置降低后，已有修为按新阈值补结算；阈值提高后不回退已达节点
  - 实现：
    - [ ] 迁移：修为分录、角色成长
    - [ ] `domain/realm`：入账、节点提升、解锁发放、突破；调 `rules/realm`
    - [ ] 突破资格检查写成接口，本阶段注入“修为圆满即有资格”，文件头注释写明 P3 换成试炼资格
    - [ ] 发 `progress.cultivation.changed`、`progress.node.reached`
  - 完成标准：测试通过；BASE-B12 对炼气到筑基这一次通过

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
  - 合入说明（26944cc3）：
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
  - 合入说明（89a7328b）：
    - 迁移 00035 `buyback_entries`（`character_skill_loadouts` 草案顺延为 00036；与草案差别见 `persist/README.md` §8.10.10）。实例在 `NPC_BUYBACK_ESCROW`、`location_ref_id` 为条目 ID；`expires_at` 为出售提交时刻 + 配置时长的绝对时刻。
    - `SHOP_SELL`：只收本角色背包里的装备实例。出售所得 = 生成时计提的 `vendor_liability`（`rules/econ.SaleProceeds`，教学装为 0），入账 `business_type SHOP_SELL`、来源沿用实例自身来源分类（待确认），事件带 `liability_settled`。拒绝：锁定 `ASSET_ITEM_LOCKED`，解锁冷却内 `ASSET_UNLOCK_COOLDOWN`，其他不收 `SHOP_NOT_SELLABLE`，`expected_total` 不符 `SHOP_PRICE_CHANGED`。堆叠（含购买所得的绑定商品）、套装、唯一、测试标记、任务物不收。批量（多于一件）时 `ACCOUNT-INVENTORY-RULES-V1` 的 `sell.batch_protected_quality_ids`（bao、xian、shen）、`sell.batch_protected_aptitude_band_ids`（superb、natural_limit）及已强化、已重铸件不能进批量。
    - 回购上限：按 DEC-2026-155 先进先出挤掉最早条目（`EXPIRED_SALVAGED`/`EVICTED`，实例销毁）；“先提示”由 `ShopSellPreview.evict_count` 与 `ShopView.buyback.near_full` 给客户端，结果带 `buyback_evicted`。
    - `SHOP_BUYBACK`：冲正出售分录、原实例回到背包最低空位；拒绝 `SHOP_BUYBACK_EXPIRED`、`SHOP_PRICE_CHANGED`、`BAG_FULL`、`WALLET_INSUFFICIENT`，拒绝时条目保持有效。
    - 到期：`shop.Expirer` 按 ASSET-TX-V1 清理节奏逐条单事务关闭（`EXPIRED_SALVAGED`/`EXPIRED`）再销毁，装配在 `cmd/shj-gameserver`。`ShopView.buyback`、`buyback_items` 由 Viewer 填，带每条的 `buyable`/`block_error_code`；`Viewer.SellPreview` 已备好，`ShopSellPreviewRequest` 的世界侧接线待 A 线。
  - 完成标准：NS-08、NS-09、TX-009 通过

- [x] **P2-B12 界碑发现与区域传送收费**（S；依赖 P2-B02、P2-S04）
  - 依据：`02_requirements/24`§6；`02_requirements/09`§7；`02_requirements/15`§11；FR-TELE-001
  - 测试先行：
    - [x] 界碑激活记录按角色永久保存，重复激活不重复写（0c71d21b，`persist/landmarkdb`）
    - [x] 目的地未激活时传送被拒，不扣费（NS-05，用含昆仑的测试配置夹具）
    - [x] 已激活时：扣费与“角色所在地图和落点”在同一事务提交（NS-06）
    - [x] 任一营地传回山海城的费用固定取最低倍率，与角色境界无关（NS-13）
    - [x] 余额不足被拒；事务失败时不扣费、位置不变
    - [x] 成功后用同一 `request_id` 重试返回相同目的地，不再扣费
    - [x] 山海城默认可达；复活与回城不收传送费但记录来源
  - 实现：
    - [x] 迁移：界碑发现（00021，0c71d21b）；00024 位置事务补偿标记与作废记录
    - [x] `domain/transport`：激活、传送；费用调 `rules/econ`
  - 完成标准：NS-05、NS-06、NS-13 通过
  - 进展（2026-12-09）：`rules/econ.TeleportFee`（ceil(base×√r)，50 对五档得 50/71/100/142/200）；`gamedata/bind.BindTransport` 绑定 `npc/transport`（基础费用参数、`r_source` 倍率：DESTINATION_REGION 取目的地图所在区域的 `region_realm`，FIXED_ONE 取 1）；`domain/transport` 注册 TELEPORT 资产命令（界碑、价格与币种比对、余额减在途预留、扣费分录、`relocdb.RelocateIn` 写地图与落点，一个事务）与目的地列表 `Lister.Destinations`（世界侧接线见 `A.md` 他方请求）；`cmd/shj-gameserver` 装配（落点取本进程已烘焙地图的出生点）。`relocdb`：`Fees` 只对非补偿的 TELEPORT 调用（`Chargeable`），回城、复活、区域出口、GM 的 `reason` 即来源；`Compensation` 进幂等比较；补偿事务提交时原请求号（去 `:rollback`）没有记录则同一事务记作废行，迟到的原正向事务回 `REQUEST_ID_REUSED`、不写位置（迁移 00024，`persist/README.md`§8.13）。新表 `world/risk_levels`（六档，行 ID 同 tokens），`npc/transport` 加必填 `currency_id`、`risk_id`，`world/regions` 加 `region_realm`；正式路线数据 D 线录（`D.md` 他方请求）。测试：`domain/transport/teleport_db_test.go`、`relocdb_test.go`、`bind/transport_test.go`、`econ/teleport_test.go`
  - ISS-280 裁决落实（总指挥 2026-12-09）：①`region_realm` 每个区域必填（Schema 必填 + 绑定时全表检查），正式 `world/regions` 按 24§6.1 价目补齐、请 D06 复核；②`risk_id` 取目的地图场景风险（营地 `field`、山海城 `safe`），样例与夹具照此；③扣费分录改用去向分类 `SINK`、子类 `SERVICE_FEE`（迁移 00025，`wallet.SourceSink`、`wallet.SinkServiceFee`，`persist/README.md`§8.8），以后的 NPC 服务费照用，不改 proto；④领域事件 `transport.trip.completed`（DOMAIN，`telemetry/events.yaml`）在传送提交后发，重放不发；补偿回滚的那条由世界发（`compensated = true`，`A.md` 他方请求）；⑤`npc/shops` 的 TRANSPORT 服务必填非空 `route_ids`（其他类型不得有，绑定时查路线存在），`Lister.Destinations` 改按服务 ID 列、按 `route_ids` 顺序，不回退成全部路线；正式服务行 D06 录（`D.md` 他方请求）。ISS-281：没有世界地图远程入口（`npc_entity_id = 0` 世界侧拒绝，A.md 已改口径）；驿站 NPC 与界碑实体都按 TRANSPORT 服务建模；列表照列未激活路线只做标记（`TestDestinationsKeepUndiscoveredRoutes`）；回山海城固定费用单独一行（样例 `route_qq_city`）

- [ ] **P2-B13 任务状态机与目标进度**（M；依赖 P2-B04、P2-S04）
  - 依据：`02_requirements/14`§3、§4、§5、§14、§15；`05_technology/02`§10；`06_data/03`§7 的任务事件；`06_data/04`§9.1；FR-QUEST-001
  - 测试先行：
    - [ ] 状态只走技术合同§10 列出的边：`HIDDEN → TRIGGERABLE → AVAILABLE → ACTIVE → COMPLETABLE → REWARDING → COMPLETED`，以及放弃、失败、版本冻结各分支；其他迁移被拒
    - [ ] 接取时固化任务版本、目标版本、奖励版本；配置热更后进行中的任务目标数量不变
    - [ ] 目标类型本阶段实现：击败、交互、探索、机制、对话选择、收集；其余类型在配置里出现时加载失败并提示“本阶段未实现”
    - [ ] 进度只由服务端领域事件推进；同一根事件对同一目标最多计一次
    - [ ] 击败类目标要求取得有效奖励或贡献资格；召唤物和无奖励的怪不计
    - [ ] 放弃后回到可接取，再接时进度从零开始；主线不可放弃
    - [ ] 跨业务日不重置主线
    - [ ] 同一任务同一角色只有一个进行中的实例；并发接取只有一个成功
    - [ ] 断线重连后进度与数据库一致；对话选择未提交时恢复到未选择
    - [ ] 前置图：未完成前置时任务不可见或不可接
  - 实现：
    - [ ] 迁移：任务实例、目标进度
    - [ ] `domain/quest`：接取、放弃、进度推进、可提交判定；订阅 P2-S04 的领域事件
    - [ ] 发 `quest.instance.accepted`、`quest.objective.progressed`、`quest.instance.completed`、`quest.instance.abandoned`
  - 完成标准：测试通过；每个命令的四类测试齐全

- [ ] **P2-B14 奖励资格、发放与奖励暂存**（M；依赖 P2-B13、P2-B09）
  - 约束（ISS-278）：叠进已有堆叠时一律经 `instance.MergeIn`，发 `asset.instance.merged_in` 并带本路径的 source_type；不另写加数量的路径
  - 依据：`05_technology/02`§3 的 `PENDING_CLAIM`、§9 第二段、§10；`02_requirements/25`§1、§1.1、§1.2、§2；`02_requirements/15`§6.4、§9.1 的“奖励暂存”一行；`02_requirements/14`§6；`06_data/03`§7 的 `quest.reward.claimed`；FR-QUEST-001、FR-LOOT-003、FR-ASSET-003
  - 测试先行：
    - [ ] 提交任务：先创建唯一的奖励资格，再在一个事务里消费资格并发放修为、灵石、物品；`REWARDING` 失败后只用同一任务实例 ID 和同一结算事件重试
    - [ ] 同一任务奖励并发提交两次、重复提交 100 次：只发一次
    - [ ] 四种主线奖励包的修为与灵石等于按公式算出的值（期望值调 `rules/econ`，并与奖励目录的节点快照表核对节点 1 到 8）
    - [ ] 章节内材料额度的小数累计：整数部分到账，余数带到下一任务，章节结束向下取整
    - [ ] 过渡装备：灵品表现、资质 1.00、固定一条词条、角色绑定、带进度授权标记；按门派发武器
    - [ ] 任务奖励的来源分类是 `QUEST`；除灵石外全部角色绑定
    - [ ] 背包满时提交任务：物品进奖励暂存，不落地、不丢失（BASE-B04、CORE-004 的“满包进入合法待领取路径”）
    - [ ] 从奖励暂存领取：背包有空位时入包；重复领取只到一次
    - [ ] 奖励暂存满额：新条目进入待投递队列，腾出位置后按先后补入
    - [ ] 本阶段没有对应系统的奖励项（本命魂、图鉴、外观）只生成奖励资格记录，状态为“待系统上线”，不丢弃
  - 实现：
    - [ ] 迁移：奖励资格、待领取条目
    - [ ] `domain/reward`：资格创建与消费、奖励包展开、暂存与领取
    - [ ] 发 `quest.reward.claimed`
    - [ ] 文件头注释写明：暂存到期以系统邮件退回在 P5 实现，本阶段条目不过期
  - 完成标准：BASE-B04 通过；CFG-CHK-015 对本阶段奖励包通过

- [ ] **P2-B15 主线第一章与新手引导的服务端部分**（M；依赖 P2-B14、P2-B07）
  - 依据：`02_requirements/14`§7、§8.1、§16；`02_requirements/25`§3 中 MQ101–MQ106 六行；`03_content/09`§1、§2；`06_data/03`§3 的教学事件；`07_qa/02`§3.1 的 CORE-002、CORE-009；FR-TUTORIAL-001、FR-QUEST-001
  - 测试先行：
    - [ ] 账号首个角色进入世界：强制教学五步按顺序激活，每步的完成条件由服务端判定
    - [ ] 教学怪丢失时规定时间内重生；教学掉落的门派武器是任务生成物（来源分类 `QUEST`），不经过掉落概率
    - [ ] 第三步背包满时武器直接进奖励暂存
    - [ ] MQ101 提交时不再重复发放教学中已交付的门派武器
    - [ ] 教学中断线：重连后回到当前步骤的安全检查点（CORE-002）
    - [ ] 账号已有角色完成过教学：新角色可一键跳过，跳过后只发与教学等同的绑定基础装备，不发额外资源（CORE-009）
    - [ ] 重看教学不重复发放任何奖励（CORE-009）
    - [ ] 节点解锁后的可跳过教学本阶段有三项：精英预警（随 MQ105）、属性比较、锁定；每项可跳过、可重看
    - [ ] MQ101 到 MQ106 的前置链、目标、奖励包与设计表一致；MQ106 在没有公共事件时可用“个人调查替代目标”完成，不发妖王稀有池奖励（QUEST-B02 的 MQ106 部分）
    - [ ] MQ104 本阶段只有对话与状态推进，本命魂奖励记为待发资格
    - [ ] 自动校验：任务前置图无环、每条任务有可达入口、目标引用的地图、NPC、怪物都存在
  - 实现：
    - [ ] `domain/tutorial`：教学步骤状态（按账号记录是否完成过）、跳过、重看
    - [ ] 主线第一章的服务端触发器与替代目标
    - [ ] 发 `tutorial.step.started`、`tutorial.step.completed`、`tutorial.step.skipped`
  - 完成标准：CORE-002、CORE-009 通过；QUEST-B02 的 MQ106 部分通过

- [ ] **P2-B16 角色删除与恢复、设置存储**（M；依赖 P2-B05）
  - 依据：`02_requirements/15`§3.3、§12.1 末段、§15 的 `settings`；`04_ux/02`§4.1 的 UI-ROLE-003、§4.9 的 UI-SET-001；`06_data/03`§9 的 `accessibility.setting.changed`；FR-ROLE-002、FR-SET-001
  - 测试先行：
    - [ ] 删除要求输入角色名并再次认证；任一不符被拒
    - [ ] 删除后进入 7 日回收期：角色不可登录，资产保持原状态，角色卡显示倒计时
    - [ ] 回收期内恢复到原槽位；原槽位被占时要求先释放一个槽位
    - [ ] 每账号 30 日内最多发起 3 次删除，第 4 次被拒
    - [ ] 回收期满后永久删除：角色名继续保留规定天数；实例与账本按 ID 保留可查
    - [ ] 删除、恢复、永久删除三条路径都不重新发放账号级的一次性内容（教学完成标记不重置）；删除不能把角色绑定资产转到其他角色（BASE-B02）
    - [ ] 恢复不产生 `character.creation.completed`
    - [ ] 设置分账号同步与设备本地两类：账号类写服务端，另一设备登录读到相同值；设备类不上传
    - [ ] 设置键与取值范围按登记表校验；危险预警、敌我关系、风险等级相关的键不存在“完全关闭”的取值
    - [ ] 设置带结构版本；读到旧版本时迁移到新版本
  - 实现：
    - [ ] 迁移：角色生命周期字段、设置
    - [ ] `account`：删除、恢复、到期永久删除任务
    - [ ] `domain/settings`：读写与校验；设置提交时发 `accessibility.setting.changed`（仅可访问性相关的键）
    - [ ] 文件头注释写明：改名、账号注销、宗主与悬赏等删除前置条件在后续阶段补
  - 完成标准：BASE-B02 通过；试玩清单“删除并恢复角色”“设置跨设备”两步可完成

- [x] **P2-B17 账号级测试标记与交易类入口拒绝规则**（S；依赖 P2-S00、P2-S03；**必须排在本阶段任何资产流转功能之前完成：P2-B01、P2-B02 依赖本任务，GM 发放与机器人入账也不得早于它**）
  - 说明（DEC-2026-163③）：迁移 00007（`accounts.is_test` 与 `bot_` 回填）已由 P2-S03 代为落地（e61a234c），本任务只补 `IsTestAccount` 读取接口、注册时 `bot_` 保留前缀拒绝与其余测试，不再写迁移。
  - 合入说明（2026-12-02）：勾掉表示本线可做的部分已完成；“GM 接口置位与清除”待 D 线（`D.md` 他方请求），“登录与进入世界带 `is_test`”待 A 线给 `port.Profile` 加字段（`A.md` 他方请求），两项各自补测试后再勾。“开发机上已有的 `bot_` 账号查库全部为测试账号”须开发机库先执行到 00007（随下次部署），本次未查开发机业务库
  - 依据：DEC-2026-151①（`00_governance/03`）；`AGENTS.md`§4“产品红线”末条；`05_technology/02`§3、§14 末段；`02_requirements/11`§3、§7.1；`06_data/03`§2 的 `source_class`；P1-B 他方请求中 2026-12-01 D 线（P1-D09）一条；FR-ASSET-003
  - 测试先行：
    - [x] `persist/migrations`：迁移从 P1 的库前向执行成功；`accounts.is_test` 默认假、非空；已有账号中用户名带 `bot_` 前缀的在迁移里标为真，其余不动；迁移可重复执行不报错
      - 默认、非空、回填、重复执行由 P2-S03 的 `TestAccountsIsTestBackfill` 覆盖；“从 P1 的库前向执行”由 P2-B01 的 `TestMigrationsForwardFromP1` 覆盖（P1 库里的 `bot_` 账号前向后为测试账号）
    - [ ] `account`：`is_test` 只能由运营口令下的 GM 接口或机器人注册路径置位，玩家注册与登录路径不能写它；置位与清除都写审计日志
      - 进度（P2-B17 合入时）：机器人建号路径 `ProvisionBot` 建号即置 `is_test` 并写审计日志、玩家注册恒写假（`account/testmark_test.go`）；GM 接口置位与清除在 D 线他方请求（下表 2026-12-02 一条），接上后由 D 线补测试再勾本项
    - [x] 玩家注册：用户名使用保留前缀 `bot_`（大小写不敏感）被名称校验拒绝并返回错误码；机器人走 GM 批量建号的路径不受影响，仍可建 `bot_` 账号并置 `is_test`
    - [x] 登录与进入世界：`is_test` 随会话与票据带到网关连接与 `port.Profile`，账号事件与世界埋点据此置测试来源（承接 P1-B 他方请求中 D 线一条）
      - 落地（2026-12-10，7f720162，总指挥口径）：不经票据，网关进入世界时经 `eligibility.TestAccounts`（`accountdb.Store.IsTestAccount`）读出填进 `port.Profile.IsTest`；账号不存在（`account.ErrNotFound`）按角色不存在拒绝进入，读库失败 UNAVAILABLE。世界侧：实体 `Profile.TestAccount` 随换图携带，施法、伤害、治疗、效果、安全审计、进出世界、补偿传送 `transport.trip.completed`、退还审计都置 `TestMarked`。测试 `gateway/enter_istest_test.go`、`enter_istest_integration_test.go`（连开发机库）、`world/testaccount_test.go`、`world/scene/testaccount_test.go`。账号事件（account 包）的测试来源不在本项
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


- [ ] **P2-B18 区服列表、公告与注册协议确认**（S；依赖 P2-S01；用户决定 2026-12-02，`docs/tasks/UI_QUALITY_BAR.md` 登录与注册两行）
  - 依据：`docs/tasks/UI_QUALITY_BAR.md`（登录页区服选择与公告栏、注册页协议勾选）；`02_requirements/15` 账号与登录相关节；DEC-2026-117（健康接口不暴露依赖细节）
  - 测试先行：
    - [ ] 区服列表接口（登录前可读、无需会话）：每个区服返回 ID、名称文案键、状态（正常、繁忙、维护、新服）、是否推荐、玩家所在角色数（登录后才带）；状态与推荐来自配置，不写死
    - [ ] 公告接口（登录前可读）：按生效与过期时间（绝对时间戳）筛选，返回标题键或标题、正文、发布时间、优先级；GM 可增删改并写审计
    - [ ] 注册必须带已接受的协议版本号；版本与当前不符或缺失即拒绝（错误码，资产不变）；账号记录接受的版本与时间
    - [ ] 限流与输入校验沿用账号接口的现有规则
  - 实现：
    - [ ] 区服与公告的配置表与 Schema（P2 只有一个区服时也走列表）、读接口与 GM 写接口
    - [ ] 协议版本参数与注册校验、迁移（账号表加协议版本与接受时间，取下一个空号）
    - [ ] 协议增量只增不改；字段号登记 `docs/tasks/P2/C.md` 他方请求；新错误码的文案键先请前端补
  - 完成标准：测试通过；登录前接口不泄露内部地址与依赖细节；前端可据此做区服选择、公告栏与协议勾选

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-02 | B 线（P2-B17，草稿，P1 门禁后生效） | 请 D 线在 `gmapi` 增加置位与清除账号 `is_test` 的接口（运营口令下，写审计），并让机器人注册路径（`shj-bot`）注册时置位；两项须在 P2-B17 合入后、任何资产发放之前接上 | 待处理 |
| 2026-12-02 | 主持人（P2-S03） | 已落地的迁移，B 线不再重写、只在其上写代码：00007 `accounts.is_test`（P2-B17 的迁移项已由 S03 完成，B17 只补 `IsTestAccount`、名称保留前缀与其余测试）、00008 `asset_requests`（P2-B03）、00009 `containers`、00010 `items`（P2-B01、B05）、00011 `wallets`、00012 `wallet_entries`（P2-B02）、00013 `kill_settlements`（P2-B06）。表结构与约束见 `server/internal/persist/README.md`§8.3–§8.9 | 已落地 |
| 2026-12-02 | 主持人（P2-S03） | 请按 `server/internal/persist/README.md`§8.2 的编号与 §8.10 的草案落地其余表：00014 `equipment_instances`、00015 `item_events`（B01）；00016 `ground_drops`、00017 `kill_loot_audit`（B06）；00018 `character_progress`、00019 `cultivation_entries`（B09）；00020 `character_skill_loadouts`（代 A 线 P2-A09）；00021 `shop_orders`、00022 `shop_purchase_counters`（B10）；00023 `buyback_entries`（B11）；00024 `landmark_discoveries`（B12）；00025 `quest_instances`、00026 `quest_objective_progress` 与 `quest_progress_events`（B13）；00027 `reward_entitlements`、00028 `pending_claims`（B14）；00029 `tutorial_progress`（B15）；00030 角色生命周期、00031 `settings`（B16）。先合入者取下一个空号并在 §8.2 顺延，不留空号；每张表的唯一约束与绝对到期列照 §8.11、§8.12，各带一条数据库层约束测试 | 待处理 |
| 2026-12-08 | A 线（P2-A01，4ce8963a） | 状态持久化：请在 `character_world_state` 加一列存状态列表（`port.CharacterState.Statuses`，类型 `port.Status`：状态 ID、来源、层数、绝对到期时刻），并在 `persist/worldstate.go` 读写。世界侧 `StateOf` 已填、`Join` 已恢复；现在不存，重登或重启会丢。首发状态按 DEC-2026-072 全是 REMOVE，眼下没有要存的，不急，随下一次动 worldstate 的任务一起做 | 已完成（fe3788b0）：迁移 00019 加 `statuses`、`shields`（jsonb 数组，`port.Status`、`port.Shield` 原样存取，含 A14 的持续伤害与处理器字段；绝对到期，已过期的由世界在进入时剔除），见 `persist/README.md`§5.6 |
| 2026-12-08 | A 线（P2-A14） | 位置类事务（P2-S04）：请实现世界侧接口 `world/port.Relocator`（`port/relocate.go`）：一个数据库事务内写角色当前地图与落点，目的图未到过时记“已到达”并在结果里回 `FirstArrival`，按 `RequestID` 幂等（重放返回首次结果），被拒返回带错误码的 `*port.Error`；世界在循环外调用，带超时上下文。实现后在 `cmd/shj-gameserver` 装配进 `world.Deps.Relocator`（现在为空，交接跳过事务）。同时：A01 那一行的状态列请一并存 `port.Status` 新增的持续伤害字段（`Dot`、`Ticked`、`IntervalMs`、`Handler`、`HandlerState`）和 `CharacterState.Shields`（护盾剩余量与绝对到期），否则换图保留的持续伤害与护盾在重登后丢失 | 已完成（fe3788b0）：`persist/relocdb` 实现并已装配；迁移 00020 `character_relocations`（幂等记录）、`character_map_arrivals`；扣费钩子 `relocdb.Fees` 留给 P2-B12；事务与世界存档的先后按最保守口径（不推进 `snapshot_at`，世界存档为最后写入者），待 ISS-273③ 裁决，见 `persist/README.md`§8.13 |
| 2026-12-08 | A 线（P2-A15） | 界碑与传送（P2-B12 实现时接上）：①界碑激活：请实现 `world/port.WaystoneActivator`（`port/waystone.go`）：一个事务内按角色永久记录界碑激活，幂等键 `RequestID`（世界按 `waystone:<角色>:<landmark_id>` 构造，同一角色同一界碑永远同一请求），重复激活不重复写、返回首次结果（`FirstActivation`）；激活的领域事件由事务提交时发（世界侧不发埋点，`telemetry/events.yaml` 里还没有对应事件名）；实现后在 `cmd/shj-gameserver` 装配进 `world.Deps.Waystones`（现在为空，世界不发起激活）。②传送：`Teleport` 资产命令由内核在一个事务里扣费并写角色当前地图与落点（落点 = 该路线 `npc/transport.spawn_id` 在目的图的出生点；可走 `relocdb.Fees`），成功结果回 SUCCESS；世界在提交后才移动角色（同图放置、跨图交接，交接不再调 `Relocator`，`MapTransferNotice` 原因 TELEPORT）。世界已在扣费前拒绝死亡、战斗、读条、交接中、路线不存在（INVALID_ARGUMENT）、目的图不在本进程（WORLD_MAP_UNAVAILABLE）与 NPC 不合法的命令；未激活界碑（TELEPORT_NOT_DISCOVERED）、余额、价格变动由内核判定。③回城与归营符落地走 `Relocator`，原因 RECALL，源图与目的图相同（P2 每个区域一张图） | 全部已完成（①③ 0c71d21b，② P2-B12：TELEPORT 资产命令在 `domain/transport`，一个事务扣费并经 `relocdb.RelocateIn` 写地图与落点；目的地列表的世界侧接线见 `A.md` 他方请求）：①`persist/landmarkdb` 实现并已装配进 `world.Deps.Waystones`；迁移 00021 `landmark_discoveries`（原 00021–00028 草案顺延一号）；同一请求重放返回首次结果（`FirstActivation = true`），同一界碑被别的请求激活过回 false、不写；`06_data/03` 没有界碑激活事件，暂不发事件，见 `persist/README.md`§8.14。③`relocdb` 已支持 RECALL 与源图等于目的图（不重复记到达）。②已随 P2-B12 完成 |
| 2026-12-09 | A 线（P2-A16 归营符） | 归营符的世界侧已接好：使用命令在读条完成时才交内核（读条中内核看不到，打断时交给内核的是带 `BAG_ITEM_NOT_USABLE` 的拒绝，不消耗），消耗提交后再走 `Relocator`（RECALL）。请 B 线：①把 `domain/inventory` `TestFormalConsumablesUseClosed` 改为归营符开放、求援烟标仍关闭（这条断言在 B 线目录，A 线不能改），随后由谁去掉 `item/item_templates` 里 `item_return_talisman` 的 `use_closed` 均可（A 线配置权限内，等测试改好）；②内核 ITEM_USE 对归营符照常扣 1 个、写账本，无须知道读条（世界只在读条完成时提交）；③求援烟标保持 `use_closed`（ISS-263⑤） | 已完成（a9e10b24）：测试改为归营符开放、求援烟标仍关闭，已去掉 `item_return_talisman` 的 `use_closed`；`TestReturnTalismanUse` 证明正式配置下 ITEM_USE 扣 1 个、写一条 CONSUMED 账本、重放不再扣，求援烟标仍拒绝。ISS-275① 的位置失败退还 1 张符另做 |
| 2026-12-09 | 总指挥（ISS-275① 裁决） | 归营符 ITEM_USE 已提交、位置事务失败时退还 1 张：request_id 由原请求派生、幂等，保持原绑定状态，账本记一笔退还 | 已完成（内核部分，本提交）：proto 加服务端内部操作 `ASSET_OPERATION_ITEM_USE_REFUND = 30` 与载荷 `ItemUseRefund{use_request_id}`，迁移 00022 放宽两张请求结果表的 `operation`。退还的 request_id = `refund:` + sha256(原 request_id) 十六进制前 32 位（`inventory.RefundRequestID`）。只对 `use_kind = RETURN_CAMP` 的模板生效；退还的新实例占最低空格，沿用原那一份的模板、绑定、来源（测试标记随之保留）与到期，根事件 `compensation:<原 request_id>`，账本一条 CREATED（业务类型 `ITEM_USE_REFUND`）。拒绝：原使用不存在、未成功或不是本角色的回 `ASSET_NOT_FOUND`，非 RETURN_CAMP 回 `BAG_ITEM_NOT_USABLE`，背包无空格回 `BAG_FULL`。给 A 线接世界侧：`inventory.NewRefunder(exec, clock)`，`(*Refunder).RefundChannelledUse(ctx, character, account int64, useRequestID string) (*pb.AssetCommandResult, error)`；或自己用 `inventory.NewUseRefundCommand(character, account, useRequestID, now)` 组装后交执行器。世界侧接口由 A 线在使用方定义，装配在 `cmd/shj-gameserver` |
| 2026-12-09 | 总指挥（ISS-277 裁决） | 归营符退还在背包满时：先并堆；并不进也无空格时仍回 `BAG_FULL`，记告警日志并写审计事件 `asset.refund.failed` | 已完成（本提交）：退还先并回原那一堆（还在背包里时），否则并入背包里同模板、同绑定与绑定对象、同来源分类（测试标记随之相同）、同锁定状态、同到期且未满的第一堆，再不行占最低空格新建。并入记新账本步骤 `MERGED_IN`（迁移 00023，原 00023–00037 草案顺延为 00024–00038），根事件 `compensation:<原 request_id>`，原语 `instance.MergeIn`。全满时执行器在拒绝结果存好之后写一行告警日志并发 AUDIT 事件 `asset.refund.failed`（`character_id`、`template_id`、`use_request_id`，已登记 `telemetry/events.yaml`），重放不再发；机制是新加的 `tx.Work.EmitOnRefusal`。`NewRefunder`、`RefundChannelledUse` 签名不变 |
| 2026-12-09 | B 线待办（ISS-277） | 暂存箱（pending_claims）落地后，退还并不进且无空格时改放暂存箱（ISS-277） | 待做（随 P2-B14 `pending_claims` 落地） |
| 2026-12-09 | A 线（ISS-273③ 补偿事务收尾） | `port.Relocation` 新增布尔字段 `Compensation`：世界回滚已提交交接的反向位置事务置 true（`Reason` 仍沿用原事务，TELEPORT 或 REGION_EXIT，请求号仍是原请求号加 `:rollback`），其余位置事务为 false。请 B 线：①`relocdb.Fees`（P2-B12 收费钩子）对 `Compensation=true` 的位置事务不收费；②`relocdb` 的幂等比较（`previous`）把该字段纳入内容比较（同一请求号、`Compensation` 不同按 `REQUEST_ID_REUSED`），需要时在 `character_relocations` 记下它。另：世界对结果未知（非 `*port.Error` 的错误，如超时）的位置事务会用同一请求号、同一内容重发，次数与间隔读 `ASSET-TX-V1` 的 `unknown_query_attempts_count`、`unknown_query_backoff_ms`，依赖 relocdb 现有的幂等返回首次结果 | 待处理 |
