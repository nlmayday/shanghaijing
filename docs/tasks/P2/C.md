# P2 C 线：客户端

本阶段目标：做出背包、装备、仓库、角色属性、境界与功法、商店、任务与对话、新手引导、地图与传送、设置这些界面；让四个门派都能玩；显示掉落物、精英与妖王的预警；接入山海城与黑水泽。

拥有目录：`web/**`、`e2e/**`。

共同约定：

- 资产相关的界面只显示服务端下发的视图。提交命令后进入等待状态，收到 `SUCCESS` 才更新；收到 `UNKNOWN` 时只提供“查询结果”，不允许重新提交。不做任何“先在本地显示成功”的处理。
- 属性差值、价格、费用、恢复量都向服务端取，不在客户端重算公式。
- 每个界面按 `04_ux/02` 的 Screen ID 实现，加载、空、正常、错误、禁用五种状态都要有，并进样张页。
- 错误文案的结构是“发生了什么、为什么、资产是否变化、下一步”（`04_ux/02`§7）。
- 品阶、敌我、风险不只用颜色区分，同时用边框纹样、形状或文字（NFR-UX-002）。
- 每个系统面板单独分包，gzip 后不超过 40 KB；进入战斗后商店、仓库这类资产页自动关闭（`04_ux/02`§3）。
- 界面打开与提交统一发 `ui.screen.opened`、`ui.screen.loaded`、`ui.action.submitted`、`ui.action.resulted`、`ui.error.presented`；任务里只列额外的事件。

## P2-S01 / S07 接线清单（2026-12-02 前端整理）

已做外壳里“待合同”的接线点，按合同内容分组。S01（9df525d）与 S07（679243f，`asset_views.proto`、`world_progress` 追加）都已合入，字段一览见本文件“他方请求”；按这张表逐项把 mock 换成服务端视图与命令；每项接完在这里打勾。接线点都是组件的属性或回调，外壳本身不再改结构。

1. 资产命令信封与结果码（先做 P2-C01：`web/src/state/asset/` 命令表与通用资产命令按钮）
   - [x] `request_id` 生成与保存、等待、五种结果（成功、被拒、可重试、最终失败、未知只查询）、超时先查询、重连恢复待处理命令
   - [x] 已用这套模型的外壳接上它：`ui/ConfirmDialog`（idle/pending/querying/error）、`ui/Button` 请求锁（`useAssetCommand` 的 `button`/`dialog`/`submit`）；各窗口的 `submit`/`command` 属性随第 2、3 组逐个面板接
2. 资产视图（容器、实例、钱包）
   - [~] P2-C02 物品格：待处理锁定（`pending`）、物品提示视图已接（`bag-assets.ts`、`item-detail.ts`）；新获得来源（`isNew`）协议没有字段，未接；数量上限与原因只有商店视图有，随 P2-C07
   - [x] P2-C02 对比（S07 物品对比）：差值由服务端算，结论 BETTER/WORSE/MIXED/EQUAL/EMPTY_SLOT 映射到对比面板的三档推荐；总指挥 2026-12-02 定：EMPTY_SLOT（该部位没装备）显示“明确提升”，EQUAL 不显示推荐、差值行全部显示“不变”（后端 B 线实现时登记）
   - [x] P2-C03 背包与奖励暂存：`bag-model.ts` 由资产状态层填充（物品列表、容量；容量来源与扩容节点协议未给，不显示）；奖励暂存区已接（领取、全部领取走资产命令）
   - [~] P2-C04 角色总览与装备：装备槽由资产视图填充、穿戴与卸下命令已接；属性面板视图未接（`AttributesSync` 只有有效值，没有上限与来源明细）
   - [x] P2-C05 仓库：角色仓库与账号仓库视图、冲突回执；存、取、整理命令（`onStore`/`onTake`/`onSort`）已接；不可存入标记协议没有专门字段，按角色绑定字段推出
   - [x] S07b 资产视图补充（ca1311f3）：`StackView.quality_id`、`category` 与 `ItemInstanceView.item_class`（装备、兽魂）替换背包等处由客户端物品目录补品阶的临时做法；`ContainerView.capacity_sources`（各项之和等于容量）、`next_expansion`、`capacity_limit` 接背包与仓库的容量来源与下一次扩容；`AssetViewSync.kinds_included` 让整份视图只替换列出的种类，`pending_cleared` 由服务端清待处理标记，取代客户端在命令有结果时自己清
3. 各命令消息
   - [ ] P2-C06 境界与功法：服务端视图映射、突破开关与突破命令、功法切换命令、技能装配校验与保存命令
   - [x] P2-C07 商店（S07 商店视图：商品版本、单价、限购与已购、重置、库存、可撤销购买；出售预览的 `evict_count` 接 `shop-model.ts` 的 `evictedCount`，以服务端为准、客户端不再自己算）：购买命令（`shop_id`、`offer_id`、`offer_version`、`expected_price`）、总价与出售合计、数量上限与原因、合并堆叠标记、误购撤销、出售阻止原因与单价、回购阻止原因与将满标记
   - [ ] P2-C08 任务：任务视图、接取、提交、放弃命令、奖励暂存回执（红点已看记本地，不走服务端，DEC-2026-156）
   - [ ] P2-C10 传送（S07 传送目的地：禁止原因枚举，“未发现”优先）：地图视图（发现、风险、容量、营地与界碑、每个目的地费用、禁止状态、区域地点）、传送命令。进度 2026-12-09：传送 NPC（服务类型 TRANSPORT）→ 区域传送窗口（`TeleportWindow`，目的地列表：名称、风险、费用；未发现不显示费用）→ 传送确认 → `Teleport` 资产命令（期望价与币种取视图，带 NPC），成功关窗；目的地视图 1005/1105 进 `state/asset/teleport.ts`；开关 `asset-windows.json` 的 `teleport` 先关，B12 接通后打开。`risk_id` 取 `world/risk_levels` 的行 ID（safe、field、huang、xuan、di、tian，与 tokens 的 `--risk-*` 同名，后端 2026-12-09 定），认不得按野外。世界地图界碑发起（npc 0）与地图视图等合同；`ui.confirm.decided` 埋点未发。2026-12-10 后端传送接线上线（b6caee36）后打开开关；按合同请求必须带非 0 的 NPC 或界碑实体 ID（store 对 0 不发、直接显示失败），费用变了（2182）自动重新要目的地视图、再确认按新费用发；开发机驿站 NPC 与路线随 D06 青丘驿上线，之前实机点不到，用假网络测
   - [ ] P2-C13 拾取：拾取走世界上行（S01），单取、全取一个 request_id 带一组掉落 ID、服务端逐件回结果（DEC-2026-160）；LOOT_ALREADY_PICKED 才提示“已被拾取”，LOOT_EXPIRED 不提示；背包满状态
   - [ ] P2-C13 自动拾取设置键（S07）：服务端键 `auto_pickup_enabled`、`auto_pickup_equipment`、`auto_pickup_soul`、`auto_pickup_material`、`auto_pickup_min_quality` 与设置窗口现有的 `auto_pick`、`auto_pick_<品类>`、`auto_pick_min_quality` 对应：接线时把客户端的 id 统一改成服务端键（总指挥 2026-12-02 定），`settings-defaults.json` 同步
   - [ ] P2-C11 设置与删除：账号设置视图与提交回执（`onAccountChange`/`onAccountReset`）、删除视图（阻止原因、次数、回收期天数、照常结算事项）、删除与恢复命令、角色列表的回收期字段（`RosterScreen` 的 `lifecycle`）
4. world.proto 增量
   - [ ] P2-C09 教学：步骤视图（S01 `TutorialStep`，每步 HUD 清单是 `hud_elements`，ID 与 `hud-elements.ts` 一致）替换 `tutorial-placeholder.json`；跳过获得物是 `RewardGrant`（填 `skipOffer.grants`）；世界标记是整数毫米，进 `highlights` 的 `world.pos` 时除以 1000 换成米
   - [ ] P2-C09 单项跳过、重看、帮助列表及回执（S07 `world_progress` 追加）：接 `onSkipOptional`、`TutorialHelp` 的 `onReplay` 与列表视图
   - [x] P2-C10 回城：上行 109 开始、110 取消（`onRecall`、`recall-input.ts` 的意图），下行 20、21、22、回城状态下发（开始与结束时刻、冷却到期时刻、重连后的确定结果，填 HUD 的 `recall`）；HUD `mapMarks` 由世界侧填充。进度 2026-12-09：回城部分已接（H 键与 HUD 按钮发 109，读条中 H 或 Esc 发 110；下行 20、21、22 与快照 `channel`、`recall_ready_at_unix_ms` 进状态层，`recall-view.ts` 换成 HUD 的 `recall`，打断原因加了控制、倒下、换图三条文案；自己取消短暂提示“回城已取消”，归营符写“归营”）；`mapMarks` 已由 `minimapMarksOf` 取当前地图烘焙数据（营地、区域出口），界碑与任务目标等地图视图合同。开发机复测 2026-12-09（ISS-274 新口径，总指挥验收）：Esc、走路、施法、再按 H 都是取消、不进冷却；修了站着不动时取消提示不消失（87996835）与回城被拒没有提示（4c612f60）；受伤、被控打断与城内 1054 的实机复测等后端给稳定测法再补
   - [ ] P2-C13 地面掉落快照与增量（归属、保护到期、总到期、高价值、风险魂、名称文案键）填 `SessionDeps.loot` 与 HUD 的 `loot`；强提示提前量改服务端下发。进度 2026-12-10：快照与增量进状态层、世界层光柱（fbccda53、2cb88ce1），拾取控制（5ab8f494）；本批接上 HUD：`world/loot-hud.ts` 按与自己的距离挑附近掉落（`loot-config.json` 的 `nearbyM` 3 米，只是列表与自动拾取的表现半径，拾取距离仍由服务端判定，服务端给出拾取半径后改用它），单取、全取带按钮的 request_id 发 108，在途与结果提示进列表，背包满取资产视图里背包容器的格数；强提示提前量按服务端逐件的 `expiry_warning_lead_ms`，没给时用配置；自动拾取按设置每 HUD 轮询试一次，同一件只自动发一次、离开范围再回来才重试（总指挥 2026-12-10 追加：自动拾取同一时间只有一单在途，被拒或超时没结果后退避 1 秒起、连续被拒翻倍到 8 秒，成功复位；列表半径 3 米是过渡，服务端下发拾取距离后直接用下发值，配置只做兜底且不大于服务端值）；左键点到附近的地上掉落直接拾取，远的照常走过去。等 A12a、B06、A13 上开发机后实机验收。2026-12-14：列表半径改用快照 `WorldSnapshot.pickup_range_mm`（A13，现为 3000），没下发时才用 `nearbyM` 兜底（`loot-hud.ts` 的 `pickupRadiusM`）
   - [ ] P2-C11 删除前再次验证身份：`ReverifyIdentity` 得 `reverify_token`，删除命令带上；`AUTH_REVERIFY_REQUIRED` 时回到输入口令一步
   - [x] 回位状态位：`EntityAppearance.flags` 的 `ENTITY_FLAG_RETURNING`（怪物脱战回位，ISS-179），世界层名牌或目标框显示“回位中”，回位中不可选为攻击目标的提示按服务端结果（2026-12-08：外观 flags 与 EntityFlagsChanged 接上，目标框显示“回位中”；同一事件的 IN_SAFE_ZONE 更新本人与他人的安全区状态）
5. 埋点（各外壳只报回调，由调用方发）
   - [ ] `ui.confirm.decided`（功法切换、传送确认）、`ui.flow.progressed`（教学，flow_id、elapsed_ms、exit_reason、resume 的来源）、`dialogue.line.presented`、`navigation.route.result`（任务）
6. 生成枚举：要在 `web/src/protocol/enums.ts` 用 S07 的新枚举时，把 `asset_views.proto` 加进 `web/scripts/gen-proto-enums.ts` 的 SOURCES 再生成（`make gen`）

## 任务

- [x] **P2-C01 资产状态层与命令等待模型**（M；依赖 P2-S01）
  - 依据：`05_technology/02`§1.1、§2；`04_ux/01`§5；`04_ux/02`§1 第 1 条、§7、§13 第 2、3 条；FR-ASSET-001、FR-NET-002、NFR-REL-006、NFR-UX-003
  - 测试先行（vitest）：
    - [x] 应用资产视图快照与增量后，背包、仓库、装备栏、钱包与服务端一致
    - [x] 每条命令生成一个 `request_id` 并保存到得出结果为止；等待期间同一按钮重复点击 100 次只发一条命令
    - [x] 五种结果各自的处理：成功更新视图；被拒显示原因且视图不变；可重试失败允许用同一 `request_id` 重发；最终失败显示原因；未知只允许查询
    - [x] 请求超时：先发“查询结果”，查到结果前不允许新的同类提交
    - [x] 重连后：用服务端给的“仍在处理中的命令列表”恢复等待状态，不出现资产为 0 的瞬间
    - [x] 被服务端标记为待处理的实例在界面上显示为锁定，不能再发起其他操作
  - 实现：
    - [x] `web/src/state/asset/`：容器、实例、钱包、命令表
    - [x] 通用的“资产命令按钮”逻辑（供各面板复用）
  - 完成标准：测试通过；状态层没有任何修改余额或物品位置的本地写入口
  - 进展（2026-12-02）：`web/src/state/asset/` 落地。`view.ts` 资产视图（容器、实例、堆叠、钱包、待处理标记、回购、暂存、设置；整份按请求的种类替换、增量按 ID 覆盖且旧版本不覆盖新版本，唯一写入口是服务端的 `AssetViewSync`）；`table.ts` 命令表（按按钮键，六个阶段 pending/querying/success/rejected/retryable/failed）；`session.ts` 资产会话，走世界同一条连接：命令带会话生成的 `request_id` 并与信封一致，五种结果各自处理，超时、断线、`UNKNOWN` 一律只发 `AssetResultQuery`（`IN_PROGRESS` 过一个请求超时再查、`NOT_FOUND` 变可重试、`FOUND` 按原结果），查询期间同类操作不能提交，重新上线取整份视图且旧视图保留到新视图到达，按服务端的 `PendingMark` 恢复本客户端不知道的进行中命令；`control.ts`/`react.ts` 把命令表映射成 `Button` 五态与 `ConfirmDialog` 的 querying（`useAssetCommand`）。网络层 `sendIntent` 增加可选的指定请求 ID（资产命令体与信封一致、可重试失败原 ID 重发后的回复不被当作重复丢弃）。背包接线：`panels/bag/bag-assets.ts` 由资产视图填充 `BagView`，`ConnectedBagWindow` 订阅会话（快照前加载中，待处理物品带角标）；协议没有的显示信息（配置文案、堆叠品阶与品类）由调用方目录给出，容量来源与扩容节点协议未给时不显示。资产会话暂未挂到世界页：服务端资产命令与视图在 P2-S04 之后才处理，世界页挂载随 P2-C03。2026-12-02 按 DEC-2026-162 改为断线不排队：资产快照加连接状态 `link`（online、offline、resyncing），断线与重连中资产按钮禁用并写“连接恢复后再操作”、`submit` 返回 blocked-offline；连上（首次或重连）先取整份视图、把进行中的命令与服务端待处理标记恢复出的命令都查一遍，视图与这些查询都回来后才放开

- [x] **P2-C02 通用控件增量：物品格、物品提示、对比、确认框**（M；依赖 P2-C01）
  - 依据：`04_ux/02`§5.2、§10；`04_ux/01`§6；`03_content/13`§6.1；`04_ux/03`§19 的 DISC-004；NFR-UX-001、NFR-UX-002
  - 测试先行（vitest，组件测试）：
    - [x] 物品格：品阶用颜色加边框纹样加文字标签三重表达；绑定、锁定、待处理、新获得各有角标；数量与品阶框由界面叠加，不依赖图片本身
    - [x] 物品提示：名称、品阶、资质档、基础属性、词条与档位、来源、绑定状态、适用门派与境界
    - [x] 对比面板：只显示服务端返回的逐项差值；“推荐”只有“明确提升、情景提升、无法自动判断”三种，不用单一绿箭头
    - [x] 确认框：显示对象、数量、费用和结果；没有默认勾选；等待期间按钮不可重复点击；返回键不等于确认
    - [x] 长名称、最大数值、满格时不溢出
  - 实现：
    - [x] `web/src/ui/` 增加物品格、物品提示、对比面板、数量选择器、确认框、虚拟滚动列表
    - [x] 全部进样张页，列出五种状态
  - 进展（2026-12-02，不依赖资产合同的部分）：`web/src/ui/` 新增 `ItemTooltip`、`ComparePanel`（只显示服务端差值，推荐三种）、`QuantitySelector`（上限与原因由服务端给）、`VirtualList`；`ItemSlot` 加“待处理”“新获得”角标、格子定尺寸（图标不撑大格子）、多角标换行不出格；`ConfirmDialog` 加对象、数量、费用、结果事实表；样张页新增 `item-tooltip`、`compare`、`quantity`、`virtual-list` 并扩充 `item-slot`、`confirm`，各五种状态，测试先行通过。待 P2-C01 资产合同接入：物品格待处理与新获得的来源、物品提示视图、对比差值与推荐、数量上限与原因、确认框与命令等待模型的衔接；截图待主持人确认后勾选。2026-12-02 接线（接线清单第 2 组）：对比接 S07，`state/asset/compare.ts` 请求物品对比并按面板版本丢弃旧回复，结论映射 BETTER、EMPTY_SLOT→明确提升，MIXED→情景提升，EQUAL→不显示推荐，WORSE→不显示推荐（三档没有“下降”，由差值行的下降符号表达，已报总指挥），`ConnectedComparePanel`；`ComparePanel` 推荐入参新增 `none`；物品提示由 `app/panels/item-detail.ts` 从装备实例映射；物品格待处理角标由资产视图给。未接：新获得角标（协议没有字段）、数量上限与原因（只有商店视图有，随 P2-C07）。2026-12-02 按总指挥裁决：EQUAL 不显示推荐、写“两件属性相同”（服务端不补零值差值）；WORSE 不加新档，差值行显示下降；“新获得”改由客户端本地判定：本次登录以来新进背包的实例标新，悬停或打开对应品类页签后清除（`bag/new-items.ts`，接在 `ConnectedBagWindow`；只记在内存，重新登录后重算基准）
  - 完成标准：测试通过；样张页截图经主持人确认（2026-12-02 主持人确认 02fad01 截图。待打磨，下次动物品格时一起改：“绑”角标缩到格子边长约 22%，“待处理”灰遮罩再浅一点让品阶色能看出来。资产合同接入随 P2-C01、C03）

- [ ] **P2-C17 物品快捷栏**（M；依赖 P2-C01、P2-C03 的物品使用命令；合同变更 2026-12-15，优先于本线其他未完成任务）
  - 依据：总指挥 2026-12-15 裁决（见 P2 README“合同变更”）；`04_ux/02`§5.1 技能栏
  - 测试先行（vitest，组件测试）：
    - [ ] 背包里的消耗品拖进技能栏格子后，该格显示物品图标（没有图标时占位字）与剩余数量；装备、兽魂、材料拖不进
    - [ ] 按格子的键发一条 `ItemUse` 资产命令（带 request_id），结果回来前同格不重复发；被拒显示原因
    - [ ] 冷却按 `cooldown_group`：同组物品一起进冷却，冷却时间读服务端
    - [ ] 数量为 0 时格子变灰但保留，再获得同一物品后恢复
    - [ ] 布局按角色保存；B16 之前存本地，读写接口按服务端设置的形状
  - 完成标准：测试通过；开发机上把归血散拖进快捷栏、按键使用、数量与冷却正确，1920 截图交总指挥

- [ ] **P2-C03 背包与奖励暂存**（M；依赖 P2-C02）
  - 依据：`04_ux/02`§4.4 的 UI-BAG-001、UI-BAG-002、UI-MAIL-002、§6.2；`02_requirements/15`§6；`06_data/03`§5 的 `asset.instance.inspected`；FR-BAG-001、FR-LOOT-003
  - 测试先行（vitest，组件测试）：
    - [ ] 容量显示当前格数与来源拆分（基础、境界突破赠送），以及下一次免费扩容的突破节点
    - [ ] 搜索，按品类、品阶、等级、绑定筛选；筛选为空时显示当前筛选并可一键清除
    - [ ] 移动、拆分、合并、整理、锁定、使用、丢弃各走一条资产命令；锁定物的出售与丢弃入口禁用并说明原因
    - [ ] 批量出售的默认选择只含未锁定的凡品、灵品；宝品以上不能被选入
    - [ ] 背包满时的提示与“去仓库”“去出售”两个合法下一步
    - [ ] 奖励暂存：列出来源与内容；背包不足时领取按钮禁用并说明
  - 实现：
    - [ ] UI-BAG-001、UI-BAG-002（本阶段只有批量出售，批量分解在 P3）、UI-MAIL-002（入口临时放在背包页，P5 移到邮件页）
    - [ ] 打开物品详情时发 `asset.instance.inspected`（2026-12-14：角色窗口点开装备详情时发，entry_screen UI-CHAR-001，选中换件才发；背包目前只有悬停提示、没有详情面板，详情面板做了再接）
  - 进展（2026-12-02，不依赖后端合同的外壳）：`web/src/app/panels/bag/` 的 UI-BAG-001 窗口外壳已做并进样张页（五种状态）：容量与来源拆分、下一次免费扩容节点、成就不给容量的说明、品类与搜索筛选、筛选为空一键清除、满格提示与“去仓库”“去出售”、首次空说明；视图模型 `bag-model.ts` 待 P2-C01 资产状态层填充，资产命令未接。窗口放在 `data-viewport="hud-pc"` 层里与 HUD 同一套单位缩放，整屏预览 `#/dev/screens?s=hud&win=panels`。2026-12-02 按总指挥六处意见修改：①默认落点由 `panels/window-layout.ts` 按 HUD 布局算出（角色在左上状态列下方，背包在小地图与设置下方、技能栏右边），测试检查不压任何常驻 HUD 元素；拖动时标题栏整条不出视口（`clampWindow`）；②窗口定高（`Window.heightU`），背包格子区占满剩余高度、在里面滚动，滚动条常显；③物品格按资源 ID 显示图标（`BagItem.iconId`，样张用已登记的装备、药品、材料、兽魂图标）；④角色窗口装备详情栏有最小宽度；⑤左列为门派半身立绘居中、八个装备槽分列两侧（符合 `04_ux/02`§5.2“左列为角色与八装备槽”）；⑥角色窗口不再压住自身状态下方的状态图标。2026-12-02 接线：奖励暂存区（`bag-staging.ts`、`RewardStaging.tsx`，`BagWindow` 新增可选 `staging`）列出来源与内容，领取与全部领取走 `pending_claim_take`，背包满时禁用并说明；`ConnectedBagWindow` 一并接上。背包内移动、拆分、使用等命令、容量来源与扩容节点仍未接（协议未给）；整屏预览 `#/dev/screens?s=hud&win=panels&staging=1|full`。2026-12-02 按总指挥意见改背包布局：默认落点在小地图与按钮列左边、目标框下方，高度拿到目标框下沿到技能栏上方的整段（1080 与 720 下格子区都露出 7 行）；容量压成一行（“46/70 · 基础 60 + 突破 10 · 下次扩容 金丹初期”，“成就不提供背包容量”进悬停提示）；搜索框放进品类页签同一行（`Tabs` 新增 `barExtra`）；奖励暂存始终一行（背包满的原因进悬停提示与展开后内容）；背包 340 宽 6 列、角色窗口收窄到 700，两窗并排不重叠。S07b 接线：容量来源（`capacity_sources`）、下一次扩容（`next_expansion`）、总上限（`capacity_limit`）进了 `BagView.capacity`（`sources`、`nextFreeExpandNode`、`nextExpansion`、`limit`，来源为空的旧视图仍不显示）；堆叠的品阶与品类取自 `StackView.quality_id`/`category`，兽魂取自 `ItemInstanceView.item_class`，`BagCatalog` 只剩名称；背包窗口的容量显示按总指挥的新布局另改。2026-12-08 物品操作接线（分支 c/bag-ops）：移动、合并、拆分、整理、锁定、解锁、使用、丢弃各走一条资产命令（`bag-ops-connect.ts` 的 `useBagOps`，命令描述在 `state/asset/bag-commands.ts`）。拖动落在同模板堆叠上发合并，其余发移动（`bag-drop.ts`，服务端处理交换）；右键菜单（新通用控件 `ui/ContextMenu`，已进样张页）按物品种类给使用、拆分、锁定或解锁、丢弃，锁定物的丢弃项禁用并写原因，背包无空格时拆分禁用并写“背包已满”；双击消耗品使用；拆分弹数量框拆到第一个空格；丢弃走确认框（物品名、品阶、数量、不可逆说明，不默认勾选，堆叠可选数量、整堆发 0）；整理按钮在容量行右侧，带容器版本。待处理物品不能拖、不能双击，菜单全禁用；断线时按钮与菜单项禁用并说明；拖放、使用、锁定被拒时提示条显示服务端错误码对应的已有文案，拆分与丢弃的错误留在各自对话框里；版本冲突时重新取容器视图。没做：①堆叠视图没有锁定位，所以只有装备与兽魂实例能锁定；②背包里没有按物品的“去出售”入口（只有窗口级“去出售”按钮、出售页未挂），锁定物出售的禁用留给出售页的任务；③合并是否超出单格上限客户端不预判，由服务端把余量留在源堆叠
  - 完成标准：测试通过；背包分包不超过 40 KB

- [ ] **P2-C04 角色总览、属性详情、装备页与装备详情**（M；依赖 P2-C03）
  - 依据：`04_ux/02`§4.3 的 UI-CHAR-001、UI-CHAR-002、UI-EQP-001、UI-EQP-002、§5.2、§6.2；`02_requirements/05`§10.5；FR-EQP-001、FR-EQP-002
  - 测试先行（vitest，组件测试）：
    - [ ] 角色总览：八个装备槽、基础面板；每个属性显示“当前有效值 / 上限”，被截断的部分在来源明细里显示为溢出行
    - [ ] 属性详情：按来源列出（境界裸装、各件装备、临时状态）；数值全部来自服务端
    - [ ] 穿戴、卸下、替换：提交后等服务端结果才更新装备栏与面板；门派不符、境界不足、战斗中各有禁用原因
    - [ ] 装备详情：来源怪物与地图、资质、词条、绑定；强化与重铸两栏本阶段隐藏
    - [ ] 穿戴后面板的变化量与对比面板预告的一致（都读服务端）
  - 实现：
    - [ ] UI-CHAR-001、UI-CHAR-002、UI-EQP-001、UI-EQP-002；PC 下详情在窗口内显示，验收尺寸 1920×1080 与最小 1280×720；移动端详情从右侧抽屉进入的做法移到 P9（DEC-2026-146，见 P9-C16）
  - 进展（2026-12-02，不依赖后端合同的外壳）：`web/src/app/panels/character/` 的 UI-CHAR-001 窗口外壳已做并进样张页（五种状态）：PC 三栏（角色与八个装备槽、属性“当前有效值 / 上限”与灰色溢出行、所选装备详情）；属性项与数值待 P2-C04 按服务端属性面板合同补全，穿戴卸下未接。2026-12-02 接线：`character-assets.ts` 由资产视图填充装备栏，`ConnectedCharacterWindow` 订阅会话，卸下与穿戴走资产命令（`EquipButtons.tsx`，带实例期望版本，不能穿的原因由服务端对比回复的 `block_error_code` 给）；`CharacterWindow` 新增可选 `renderActions`。属性面板视图未接：`AttributesSync` 只有有效值，没有上限与来源明细
  - 完成标准：测试通过；CORE-004 在界面上可走通；试玩清单“穿戴后攻击上升”一步可完成

- [ ] **P2-C05 角色仓库与账号仓库**（S；依赖 P2-C03）
  - 依据：`04_ux/02`§4.4 的 UI-WH-001、UI-WH-002；`02_requirements/15`§7；FR-WH-001
  - 测试先行（vitest，组件测试）：
    - [ ] 存、取、整理、筛选；容量与来源拆分的显示
    - [ ] 角色绑定物在账号仓库页的存入按钮禁用并说明原因
    - [ ] 两端并发导致版本冲突时：显示“物品状态已变化”，刷新视图，资产不变
    - [ ] 离开仓库 NPC 的距离或进入战斗时页面自动关闭
  - 实现：
    - [ ] UI-WH-001、UI-WH-002
  - 进展（2026-12-02，不依赖资产合同的外壳）：`web/src/app/panels/warehouse/` 一个窗口两种页面（`kind` 角色仓库 UI-WH-001、账号仓库 UI-WH-002）：左仓库右背包，各自滚动；仓库容量与来源拆分、下一次免费扩容节点、成就不给容量的说明；品类与搜索筛选、筛选空一键清除；点背包物品 `onStore`、点仓库物品 `onTake`、整理 `onSort`，只报意图不改本地物品；账号仓库里角色绑定物禁用并说明；版本冲突横幅按“发生了什么、为什么、资产是否变化、下一步”；`closedReason`（战斗、离开 NPC 距离）显示禁用态与原因；默认落点按 HUD 布局居中、不压常驻 HUD；样张页 `warehouse`、`warehouse-account` 五态，整屏预览 `#/dev/screens?s=hud&win=warehouse`。待 P2-C01 资产合同：存取整理接资产命令（request_id、等待、五种结果）、真实视图与冲突回执、服务端标出不可存入的物品；待世界接线：进战斗或离开 NPC 距离时真正关闭、从仓库 NPC 打开；分包体积待接成懒加载面板后核对。2026-12-02 补“角色仓库 / 账号仓库”标签页（两种都从仓库 NPC 打开，`04_ux/02`§4.4），外壳经主持人确认（190b7c1）；本任务按完成标准勾选留待 P2-C01 资产合同与世界接线之后。2026-12-02 接线：`warehouse-assets.ts` 由资产视图填充两侧，`ConnectedWarehouseWindow` 存、取、整理走资产命令（带 NPC 与期望版本），版本冲突显示“物品状态已变化”并重新取容器视图，其他被拒显示服务端原因；`WarehouseWindow` 新增可选 `sortState`、`errorNotice`。不可存入标记协议没有专门字段，按角色绑定字段推出，最终由服务端判。包装未挂到游戏页（P2-S04 之后）。2026-12-02 S07b 接线：仓库容量来源与下一次扩容取自 `ContainerView`（`warehouse-assets.ts` 共用背包的容器映射），显示用现有外壳。2026-12-08 总指挥裁决：后端 B08 仓库存取已上线（4e87ae59），但仓库只从仓库 NPC 打开，不做远程存取；协议与配置里还没有 NPC 实体，客户端也没有 NPC 交互，所以游戏页的仓库开关（`web/src/world/asset-windows.json` 的 `warehouse`）保持关闭，背包满时的“去仓库”在开关关着时不可用。NPC 实体与交互上线后，仓库与商店一起从 NPC 打开并接上距离、战斗关闭；在那之前仓库存取的联调用 e2e 探针（`window.__shjAsset`）直接发命令验证后端
  - 2026-12-14：仓库开关打开（B08 已在开发机）。实机从程掌柜打开，角色仓库 120 格、账号仓库 40 格、背包 60 格；按总指挥审图改了格子区整行定高与底边对齐、删“成就不提供容量”、去掉重复说明。存、取、整理与拒绝码的实机验证等测试角色有物品后补（GM 发放暂停，靠 A13 掉落）
  - 完成标准：测试通过；仓库分包不超过 40 KB

- [ ] **P2-C06 境界与修为、功法与技能装配**（M；依赖 P2-C01）
  - 依据：`04_ux/02`§4.3 的 UI-REALM-001、UI-ART-001；`02_requirements/06`§6、§9、§11；`02_requirements/04`§2.2；FR-REALM-001、FR-ART-001、FR-ART-002
  - 测试先行（vitest，组件测试）：
    - [ ] 境界页：当前节点、修为进度、下一节点解锁内容、下一次背包与仓库免费扩容的节点
    - [ ] 修为圆满时显示突破入口；本阶段入口标注“临时入口”，由服务端开关决定是否显示
    - [ ] 节点提升时的提示：属性变化与新解锁内容
    - [ ] 功法页：两条功法的节点说明；切换费用、是否免费、冷却剩余时间都读服务端；战斗中与安全区外切换按钮禁用并说明
    - [ ] 技能装配：未解锁的技能显示解锁节点；违反装配规则的组合不能提交并说明是哪条规则
    - [ ] 换技能或换功法后冷却显示不被刷新
  - 实现：
    - [ ] UI-REALM-001（试炼、渡劫、追赶、月契各栏本阶段隐藏）、UI-ART-001
    - [ ] 功法切换的确认框发 `ui.confirm.decided`
  - 进展（2026-12-02，不依赖合同的外壳）：`web/src/app/panels/realm/` 一个窗口“境界 / 功法”两个标签页（UI-REALM-001、UI-ART-001）。境界页：当前节点、修为进度、下一节点解锁、下一次背包与仓库免费扩容节点；`breakthroughEntry` 由服务端开关给出时才显示突破按钮，带“临时入口”；试炼、渡劫、追赶、月契各栏不渲染；节点提升提示 `NodeUpNotice`。功法页：两条功法节点说明；切换费用、免费与冷却只读视图；战斗中、安全区外、冷却中按序禁用并说明；切换确认框带事实，`onDecision` 交调用方发 `ui.confirm.decided`；技能装配草稿与保存意图，未解锁显示解锁节点，`ruleViolation` 不为空时不能保存并说明是哪条规则；冷却按绝对到期时间显示，换功法或装配不刷新冷却。样张页 `realm`、`arts` 五态，整屏预览 `#/dev/screens?s=hud&win=realm`。待合同：服务端视图映射、突破开关与突破命令、切换命令（等待、查询、五种结果）、装配校验与保存命令、埋点；待世界接线：实时的战斗与安全区状态、从角色页打开、懒加载分包体积
  - 完成标准：测试通过；试玩清单“炼气中期”“切换功法”“突破到筑基”三步可完成

- [ ] **P2-C07 NPC 商店、出售与回购**（M；依赖 P2-C03）
  - 依据：`04_ux/02`§4.7 的 UI-SHOP-001、UI-SHOP-002；`02_requirements/24`§3、§8、§9；`02_requirements/15`§8；FR-NPC-001
  - 测试先行（vitest，组件测试）：
    - [ ] 商品行显示价格与货币、持有量、绑定、限购剩余、重置时间、购买后去向
    - [ ] 数量选择不能超过限购、余额、背包容量三者的最小值
    - [ ] 服务端返回“价格已变化”：刷新页面并显示新价，不自动重试
    - [ ] 购买按钮连点只发一条命令
    - [ ] 误购撤销入口只在可撤销期内且条件满足时出现；购买确认页提示“与已有堆叠合并后不能快捷撤销”
    - [ ] 出售页的高价值过滤；回购列表显示剩余时间与项数上限；列表将满时的提示
    - [ ] 余额不足、背包满时回购按钮禁用并说明
  - 实现：
    - [ ] UI-SHOP-001、UI-SHOP-002；红名相关提示本阶段不做（P4）
  - 进展（2026-12-02，不依赖合同的外壳）：`web/src/app/panels/shop/` 一个窗口“购买 / 出售 / 回购”三个标签页（UI-SHOP-001、UI-SHOP-002），高度按内容自适应。购买：商品行显示价格与货币、持有量、绑定、限购剩余与重置时间、购买后去向；数量上限与原因读服务端；确认框带事实与合并堆叠提示，连点只发一条；价格已变化时提示新价、关闭旧价确认框、不自动重试；误购撤销入口按服务端期限显示。出售：默认只选未锁定的凡品、灵品，宝品以上不能选入；锁定与 NPC 不收的物品禁用并说明；回购列表将满提示；超上限按 ISS-181 总指挥裁决先进先出挤掉最早的回购记录，出售确认框须勾选“最早的 N 条回购记录将无法再回购”（N 按服务端给的已用与上限数出，实际以服务端结果为准）。回购：回购价、剩余时间、项数上限与将满提示；余额不足、背包满、已过期禁用并说明。战斗或离开距离禁用。样张页 `shop`、`shop-sell`、`shop-buyback` 五态，整屏预览 `#/dev/screens?s=hud&win=shop&tab=buy|sell|buyback`。待合同：商店视图映射、购买命令字段（request_id、shop_id、offer_id、offer_version、expected_price）、服务端给总价与出售合计、数量上限与原因、合并堆叠标记、撤销条目与撤销命令、出售阻止原因与单价、回购阻止原因与将满标记、五种结果、埋点；待世界接线：从商店 NPC 打开、战斗与距离真正关闭、背包“去出售”跳到出售页、懒加载分包与 40 KB 核对。2026-12-02 接线（接线清单第 3 组）：`state/asset/shop.ts`（商店视图、出售预览的请求与回复）、`shop-commands.ts`（购买带 shop_id、offer_id、offer_version、expected_price=单价×数量的 bigint；撤销；出售带预览的合计作 expected_total；回购带回购价）、`panels/shop/shop-assets.ts`（视图映射）、`ConnectedShopWindow`（照背包的写法订阅资产会话，命令走资产会话，成功后重新取商店视图）。外壳金额改为 bigint、商品版本改数字；出售确认框的“最早的 N 条”与合计取服务端预览（`evict_count`、`total`），客户端不再算，预览没回来时出售按钮禁用；价格已变化时提示新价、关旧价确认框、重取视图、不重试；撤销只显示服务端判可撤销的最近一笔，撤销失败显示服务端原因；不可购买的商品显示服务端原因码对应的文案。协议没给的：回购“余额不足、背包满”的阻止原因与“将满”标记（现在不预先禁用，回购被拒时显示服务端原因；将满按“条数已达上限”显示）、限购周期（只有重置时刻，按日显示）、购买后去向（数量上限已含背包空间，按进背包显示）。窗口包装未挂到游戏页，待世界接线：从商店 NPC 打开、战斗与距离真正关闭、背包“去出售”跳到出售页、懒加载分包与 40 KB 核对；埋点未接。2026-12-02 修缺陷（总指挥）：出售预览请求失败（服务端错误或超时）不再停在“正在核对”——整份背包的预览失败时出售页显示服务端原因与“重试”，所选物品的预览失败时工具栏写原因、给“重试”，出售按钮保持禁用（`shop.ts` 的 `previewErrors` 与 `retryPreview`）
  - 2026-12-14：商店开关打开（B10 世界侧已在开发机）。实机从顾长林打开；按总指挥审图把商品行精简为两行（名称；单价与限购余量，钱不够标红），绑定、去向、重置时间与买不了的原因挪到详情，底栏显示一次“我的灵石”，标题带店主名。购买与撤销用 wire 打怪得来的灵石补测
  - 完成标准：测试通过；NS-12 在界面上的表现正确；商店分包不超过 40 KB

- [ ] **P2-C08 任务日志、任务详情、追踪与对话**（M；依赖 P2-C01）
  - 依据：`04_ux/02`§4.6 的 UI-QUEST-001、UI-QUEST-002、§5.1、§8；`02_requirements/14`§3、§13；`03_content/09`§1；`06_data/03`§7 的 `dialogue.line.presented`、`navigation.route.result`；FR-QUEST-001
  - 测试先行（vitest，组件测试）：
    - [ ] 任务日志按类型分组；HUD 追踪条数上限读配置（`02_requirements/14`§3 写 8 条、`04_ux/02`§5.1 写 3 条，两处不一致，已列入 P2-S00 的待裁决项，裁决前按 3 条布局、数据层支持 8 条）
    - [ ] 任务详情：目标与进度、奖励及其绑定说明、替代路径说明；主线没有放弃按钮
    - [ ] 可提交任务才显示红点；提交或查看后清除
    - [ ] 对话框：单屏不超过 70 个汉字，连续不超过 4 屏；可跳过；选项标明是否影响任务结果
    - [ ] 文本全部来自文案键；缺键时显示键名并上报，不显示空白
    - [ ] 导航：点追踪条目后寻路到目标的合法交互距离；连续重算失败时停止并提示
    - [ ] 背包满时提交任务：提示奖励将进入奖励暂存
  - 实现：
    - [ ] UI-QUEST-001（悬赏、试炼、周任务各页签本阶段隐藏）、UI-QUEST-002、HUD 任务追踪、对话框控件
    - [ ] 发 `dialogue.line.presented`、`navigation.route.result`
  - 完成标准：测试通过；主线第一章六节能在界面上接取、追踪、提交
  - 进展（2026-12-02，不依赖合同的外壳）：`web/src/app/panels/quest/` 任务窗口（UI-QUEST-001 日志 + UI-QUEST-002 详情，左日志右详情，各自滚动，高度按内容自适应）：按主线、支线分页签，悬赏、试炼、周任务页签本阶段不渲染；详情含目标与进度条、奖励与绑定说明、替代路径说明，主线不显示放弃；可提交才有红点；背包满时提交提示奖励进入奖励暂存。`hud/QuestTracker.tsx` 左侧中部追踪，条数上限从配置读（按 3 条布局，数据层支持 8 条），点条目报 `onNavigate`，寻路中、已停止、连续重算失败三种提示。`ui/DialogueBox.tsx` 对话框控件：单屏不超过 70 个汉字、连续不超过 4 屏、可跳过、选项标明是否影响任务结果；缺键显示键名并上报。样张页 `quest`、`quest-tracker`、`dialogue` 五态，整屏预览 `#/dev/screens?s=hud&win=quest`。2026-12-02 按总指挥对五处缺口的裁决（DEC-2026-156，ISS-183–187）修改：追踪数据层 8 条、HUD 默认展开 3 条，其余收成“另有 N 条”一行，点开在本格内滚动展开、可收起；角色、境界等窗口可以盖住追踪栏；支线放弃确认框写明“进度将清零，可重新接取”；“共享 / 风险”信息 P2 不显示；红点“查看后清除”由客户端本地按“任务 ID + 状态”记（`quest/quest-seen.ts`，按角色存，存储不可用时退回内存），不发服务端命令；“寻路中”“追踪中”标签改用新 token `--c-jade-text`（对背景与面板对比度不低于 4.5:1，进 tokens 对比度测试）。待合同：任务视图映射、接取与提交与放弃命令、奖励暂存回执、`dialogue.line.presented` 与 `navigation.route.result` 埋点；待世界接线：真实寻路与合法交互距离、从 NPC 打开对话、懒加载分包体积

- [ ] **P2-C09 新手引导表现层**（M；依赖 P2-C08、P2-C04）
  - 依据：`02_requirements/14`§7.2、§7.3；`04_ux/01`§8；`04_ux/02`§6.1；`06_data/03`§9 的 `ui.flow.progressed`；FR-TUTORIAL-001
  - 测试先行（vitest）：
    - [ ] 教学步骤由服务端下发；客户端只负责按步骤显示高亮、提示和可用控件
    - [ ] 强制教学期间每一步只显示该步需要的界面元素（第一步只有移动控件与目标光圈）
    - [ ] 断线重连后回到服务端给的当前步骤
    - [ ] 一键跳过只在服务端允许时出现；跳过前说明将获得什么
    - [ ] 可跳过教学（精英预警、属性比较、锁定）各有跳过与重看入口
    - [ ] 教学里的关键操作提示不依赖可跳过的对白
  - 实现：
    - [ ] 教学覆盖层：高亮、箭头、提示条；重看入口放在设置页的帮助一栏
    - [ ] 每步进入与退出发 `ui.flow.progressed`
  - 完成标准：测试通过；CORE-002、CORE-009 在界面上可走通；试玩清单前四步可完成
  - 进展（2026-12-02，不依赖合同的外壳）：`web/src/app/panels/tutorial/` 教学覆盖层只吃服务端给的“当前步骤”（`TutorialView`，不自己记步骤，重连后显示服务端给的那一步）：按步骤画高亮框与箭头（HUD 元素的框直接取 `HUD_LAYOUT` 的格子）、PC 移动提示卡（W A S D／方向键／左键点地，对应手机摇杆）、世界目标光圈（位置由世界层投影，相对屏幕中心的设计单位）；提示条独立于 `DialogueBox`；强制教学用 `hudWhitelist` 给 `Hud` 新增的可选属性 `visibleElements`（不给时全部显示，断线横幅、被顶号、死亡界面不受限制），第一步 HUD 全收起；一键跳过只在服务端给了 `skipOffer` 时出现，先用确认框写明还剩几步、直接获得的绑定物品、不发其他资源；可跳过教学有“跳过此教学”入口与重看提示；`TutorialHelp` 是帮助一栏的重看列表（设置页 P2-C11 之前只进样张，不接 HUD 设置按钮）；每步进入与退出报 `onFlowProgressed(stepId, "enter"|"exit")`。样张页 `tutorial`、`tutorial-help` 五态，整屏预览 `#/dev/screens?s=hud&tutorial=1&step=n`（1–5 强制，6–8 可跳过）。待合同：教学步骤视图（字段名、HUD 元素 ID、高亮对象）、一键跳过与可跳过教学的跳过、重看命令与回执、`ui.flow.progressed` 的 flow_id、elapsed_ms、exit_reason、resume 字段来源；待世界接线：目标光圈的地面绘制与屏幕投影、背包与对比界面里的高亮、引导分包体积。2026-12-02 按总指挥对八处缺口的裁决（DEC-2026-157，ISS-188–195）修改：提示条移到技能栏上方、底部居中，一行布局，上沿不进中央 60% 区域（`tutorial-layout.test.ts` 量位置）；每步可见的 HUD 元素读占位配置 `tutorial-placeholder.json`（元素 ID 写错报错），合同落地后改由服务端随步骤下发；断线横幅、被顶号框、死亡界面始终可见；加载中与重连中保持上一步的名单（`useHudWhitelist`），读取失败显示完整 HUD 并给错误提示；世界标记改为世界坐标（米），由客户端按镜头投影（`MarkerProjector` 收世界坐标）；跳过入口在服务端允许时始终显示

- [ ] **P2-C10 世界地图、区域地图、传送确认与回城读条**（M；依赖 P2-C01）
  - 依据：`04_ux/02`§4.6 的 UI-MAP-001、UI-MAP-002、UI-MAP-003、§4.2 的 UI-HUD-007；`02_requirements/15`§11；`02_requirements/24`§6；`02_requirements/09`§7；FR-TELE-001、FR-MAP-001
  - 测试先行（vitest，组件测试）：
    - [ ] 世界地图只显示已发现的区域、营地、界碑；未发现的区域显示为未知
    - [ ] 区域地图显示入口、复活点、任务目标；不显示敌对玩家和未发现的稀有怪
    - [ ] 传送确认框：目的地、费用、禁止状态；未发现、战斗中时确认按钮禁用并说明；失败时提示“未扣除灵石”
    - [ ] 费用数字来自服务端
    - [ ] 回城读条：进度条、中断原因、冷却剩余；重连后显示服务端给的确定结果
    - [ ] 小地图：营地、界碑、区域出口、任务目标标记（2026-12-08 游戏页小地图已接营地与区域出口，取当前地图烘焙数据；界碑与任务目标等地图视图合同给数据后接；HUD 小地图各档以自己为中心）
  - 实现：
    - [ ] UI-MAP-001、UI-MAP-002、UI-MAP-003、UI-HUD-007 的回城部分（撤离部分在 P4）
    - [x] 传送确认发 `ui.confirm.decided`（2026-12-14：事件由后端 4d6d3875 登记；screen_id UI-MAP-003、confirm_type teleport、cost 取视图费用，取消带 cancel_reason cancel；risk_items 暂传空串，目的地风险档位不算确认风险项）
  - 完成标准：测试通过；NS-05、NS-06 在界面上的表现正确
  - 进展（2026-12-02，不依赖合同的外壳）：`web/src/app/panels/map/` 一个地图窗口“世界地图 / 区域地图”两个标签页（UI-MAP-001、UI-MAP-002，区域地图从世界地图进入，定高、水平居中、不压常驻 HUD）。世界地图：只显示已发现的区域与已到达的营地、界碑；未发现的区域只显示“未知区域”，视图里带了名字与营地也在显示层过滤；每个区域标风险（颜色加形状）、关闭、容量档位；已激活界碑且不是当前营地才有“传送”入口。区域地图：放大复用 `hud/MiniMap`（地形底、阻挡、营地、自己的朝向箭头）加右侧按类的地点列表；地点按白名单只画出入口、复活点、任务目标、营地、界碑，敌对玩家、稀有怪、隐蔽资源一律过滤，不画实时实体点。`TeleportConfirm`（UI-MAP-003）：目的地、费用（原样取服务端视图，不按倍率重算）、风险、结果事实；未发现优先、其余按服务端给的禁止状态（`02_requirements/24`§6.2 全表）禁用并说明；失败提示“未扣除灵石”；结果未知时查询态；决定交调用方发 `ui.confirm.decided`。`hud/RecallBar`（UI-HUD-007 回城部分）：HUD 新增临时格 `recall-bar`（技能栏与取消区之间，不压任何元素、不进中央 60%），进度按服务端开始与结束时刻、冷却按绝对到期时刻，中断原因（受击、移动、施法、取消），重连中“正在确认”、重连后显示服务端给的确定结果。小地图加地点标记（营地、界碑、区域出口、任务目标，形状颜色各异），图例按地图上实际有的地点多一行。样张页 `map`、`map-region`、`teleport`、`recall` 五态；整屏预览 `#/dev/screens?s=hud&win=map[&tab=region]`、`win=teleport`、`recall=channel|interrupted|cooldown|resumed`。2026-12-02 按总指挥对八处缺口的裁决（DEC-2026-158，ISS-196–203）修改：小地图下方那排加回城按钮（`recall` 格，在网络左边；`onRecall` 给了才显示，可进教学白名单），回城快捷键放 `world/input/combat-config.json` 的 `recallKeys`（占位 H，待 UX 定），`recall-input.ts` 把按键换成意图（读条中再按回城键或按 Esc 取消，移动取消由移动输入发）；HUD 小地图去掉常显图例，悬停小地图时浮出；区域地图图例常显、合成一行，去掉“怪物、玩家”；成功回城冷却只显示服务端到期时间；世界地图 P2 用区域卡片列表。待合同：地图视图（发现、风险、容量、营地与界碑、费用、禁止状态、区域地点）映射、传送命令（request_id、等待、查询、五种结果）、回城开始与取消命令与回城状态下发、埋点；待世界接线：从小地图或快捷键打开地图、回城键、从传送 NPC 打开确认框、导航、懒加载分包体积（2026-12-02 已接从小地图与 M 键打开地图、懒加载分包；回城键、传送 NPC、导航仍待接）
  - 待办（2026-12-02 总指挥，不急，随大地图的阶段做）：区域边长超过约 250 米时，HUD 小地图改为以玩家为中心的局部视图（显示半径放配置），整张图只在区域地图里看。小地图框保持正方形（w01 为 220×220，样张地图的上下空带不处理）
  - 世界接线（2026-12-02，地图视图合同之前）：游戏页按 M（读 `panels/panel-keys.json`，焦点在输入框里不生效）开关地图窗口，点 HUD 小地图也能打开（`Hud` 新增可选 `onOpenMap`，小地图整块成按钮）。区域地图取当前地图的烘焙数据（`map/bake-map-view.ts`：安全区当营地、复活点、区域出口 GATE；烘焙解析新增 `markers`、`respawnPoints`），界碑与任务目标没有数据不画；世界地图只显示当前区域，每个区域出口一个“未知区域”，人数档位没有数据不显示（`RegionView.load` 可为空）。传送合同未落地：视图里没有费用与已激活界碑，传送入口不出现。地图窗口懒加载分包 11.3 KB（`GameMapWindow`）；快捷键列表里地图 M 去掉“即将开放”

- [ ] **P2-C11 设置、角色删除与恢复**（M；依赖 P2-C01）
  - 依据：`04_ux/02`§4.9 的 UI-SET-001、§4.1 的 UI-ROLE-003；`02_requirements/15`§3.3、§12；`04_ux/01`§9；FR-SET-001、FR-ROLE-002、NFR-UX-004
  - 测试先行（vitest，组件测试）：
    - [ ] 设置项标明“账号同步”或“仅本设备”；账号类提交到服务端，设备类写本地存储
    - [ ] 操作分类含点地移动、选中后自动普攻（默认关闭）（摇杆固定或浮动移到 P9，DEC-2026-159、ISS-204）
    - [ ] 没有任何选项能完全关闭危险预警、敌我关系标识
    - [ ] 恢复默认前列出将被重置的范围
    - [ ] 删除角色：要求输入角色名；回收期倒计时；恢复按钮；达到删除次数上限时的说明
    - [ ] 低画质档下预警仍然显示（截图比对，BASE-B09 中本阶段已有的画质项）
  - 实现：
    - [ ] UI-SET-001（画面、音频、操作、镜头四个分类；社交与通知分类在后续阶段）、UI-ROLE-003
  - 完成标准：测试通过；试玩清单最后两步可完成
  - 进展（2026-12-02，不依赖合同的外壳）：`web/src/app/panels/settings/` 设置窗口（UI-SET-001）画面、音频、操作、镜头四个分类加“帮助”一栏（放 P2-C09 的 `TutorialHelp`），社交与通知不渲染；定高、水平居中、不压常驻 HUD（`window-layout.ts` 新增 `settings`）。每项标“账号同步 / 仅本设备”（实线与虚线标签，不只靠颜色）：操作分类按账号，只报 `onAccountChange` / `onAccountReset` 意图、显示服务端视图的值，已提交未回执标“同步中”，提交失败显示“未保存”与原因，账号视图没到时账号项禁用并说明；画面、音频、镜头按设备，写本地存储（`settings-store.ts`，照 `quest-seen.ts`：存储不可用或内容损坏退回内存，非法值退回默认）。操作分类含左键点地移动、选中后自动普攻（默认关）、重新开启敌对模式首次攻击确认与重度红名确认；摇杆固定或浮动是手机项，放到 P9 不渲染。画面只放渲染已有的项：画质两档（与 `telegraph-style` 的 `RenderQuality` 共用）、帧率上限、队友特效不透明度、伤害数字。危险预警与敌我关系标识不受任何项控制（`displayOf` 固定 always，测试把每一项拨到任一端、全部拨到最省一端都检查低画质下预警仍有填充、描边与敌方斜纹），画面页写明始终显示。恢复默认先用确认框列出当前分类将被重置的每一项及其范围。HUD 设置按钮：`Hud` 新增可选 `onOpenSettings`，给了才启用（不给时照旧禁用并说明），世界页接线留后。`web/src/app/panels/roster/` 删除与恢复（UI-ROLE-003）：`RoleDeleteDialog` 输入完整角色名才能确认，写明回收期天数、删除次数、市场托管与分红照常结算、需再次验证身份；宗主、个人悬赏、灵脉战名单、在线、删除次数上限等阻止原因只取服务端视图，禁用并列出（客户端不按次数判定）；`RoleRecycle` 回收期倒计时按服务端给的绝对到期时刻算（每 30 秒刷新）、显示到期时刻、恢复按钮（没有空槽时禁用并说明）；`RosterScreen` 新增可选 `lifecycle`，给了才显示删除入口与回收期卡，不给时选角屏不变。文案新表 `zh-CN-settings`、`zh-CN-role-delete`（删除文案随选角分包，首屏 60.0 KB 不变，选角分包 4.1→5.7 KB）。技能表现试验页 `#/dev/fx?quality=low` 切低画质档供预警截图比对（`SessionDeps.renderQuality` 可选，默认高）。样张页 `settings`、`role-delete`、`role-recycle` 五态；整屏预览 `#/dev/screens?s=hud&win=settings[&tab=audio|controls|camera|help]`、`s=roster&del=recycle|confirm|quota`。待合同：账号设置视图与提交命令（request_id、回执、错误码）、删除视图（阻止原因、次数、回收期天数、照常结算事项）、再认证流程、删除与恢复命令（等待、查询、五种结果）、角色生命周期字段进角色列表；待世界接线：HUD 设置按钮打开窗口、画质与伤害数字等设备项交给世界层、设置分包懒加载体积（2026-12-02 已接，见下方“世界接线”）。2026-12-02 按总指挥对八处缺口的裁决（DEC-2026-159，ISS-204–211）修改：操作页加快捷键只读列表（移动、普攻、技能 1–8、回城、地图、背包、角色、取消目标；键位读 `world/input/combat-config.json`、`move-input.ts` 与新的 `panels/panel-keys.json`（地图 M、背包 B、角色 C 为占位），`hotkeys.test.ts` 检查与 HUD 显示的键名一致）；镜头页加“镜头远近”（渲染配置的标准 25 米与 24、30、36 米三档，标“试用”，世界接线时按选择换画框）；全部默认值移到 `settings/settings-defaults.json`（标占位，待设计确认）；回收期中的角色仍占原槽位
  - 世界接线（2026-12-02，账号设置合同之前）：HUD 齿轮打开设置窗口（游戏页给 `onOpenSettings`，懒加载分包 `GameSettingsWindow` 8.6 KB）。设备项即时生效：设置存储变化经订阅推给世界层（`world/display-settings.ts`，只推变了的项，不在每帧读本地存储）——镜头远近运行中换画框（`camera-frame.ts` 的 `setCameraPreset`，视口变换、镜头夹边、地面裁剪都读当前画框）、伤害数字开关、队友特效不透明度（别的玩家的施放、命中、效果画在单独一层按设置降低不透明度，区域与预警类不降低）、帧率上限（Pixi ticker `maxFPS`）、画质。账号项暂存本地（`createLocalAccountSettingsStore`，键 `shj.settings.account_local`），`SettingsWindow` 新增 `accountMode`（默认 `server`，游戏页用 `local`），local 模式行上标“同步即将开放”；点地移动、自动普攻、两个确认、自动拾取在世界层还没有对应开关，暂只保存不生效
  - 待办（2026-12-02 总指挥，P2 内修）：浏览器窗口尺寸变化后，已打开的窗口超出视口的要收回视口内（现在保持原来的像素位置）。2026-12-14 已做：`ui/Window` 监听 resize，超出视口的按拖动同一套夹取收回，没超出的不动
  - 待办（2026-12-02 总指挥）：改键 P2 不做，后续阶段在快捷键列表上开放改键；“镜头远近”是否正式开放待 UX；世界接线时回城 H、地图 M、背包 B、角色 C 四个键要真能开关对应窗口或发回城意图，接上后去掉快捷键列表里的“即将开放”（`hotkeys.ts` 的 `comingSoon`）。2026-12-02 地图 M 已接上并去掉“即将开放”；回城 H、背包 B、角色 C 仍保留。2026-12-14：回城 H 已接上，去掉标记；背包 B、角色 C 改为跟 `world/asset-windows.json` 的窗口开关走（2026-12-08 已打开，所以现在都不标）

- [ ] **P2-C12 四门派技能栏与战斗表现**（M；依赖 P2-S01、P1-C10、P1-C11）
  - 依据：`04_ux/02`§4.2 的 UI-HUD-003、§9；`02_requirements/04`§5–§8；`03_content/13`§5；`02_requirements/09`§3.3 末段；FR-CLASS-001、FR-CBT-003、FR-CBT-004
  - 测试先行（vitest）：
    - [ ] 指向方式按技能配置生成：自身、锁定目标、友方目标、方向、落点、二段释放；不为单个技能写特例界面
    - [ ] 友方目标技能在没有选中友方时默认对自己
    - [ ] 条件技能（需要目标带某状态）在条件不满足时禁用并说明
    - [ ] 状态图标：自身与目标的增益、减益、控制；层数与剩余时间来自服务端；被控制时技能键显示“被控”（总指挥 2026-12-02 打磨：自身状态框下的剑气层数现在只是方框里一个数字，做这一项时换成正式状态图标加层数角标）
    - [ ] 治疗数字、护盾条、被净化提示（2026-12-08 治疗数字已做：接 HealDone，“+”号加治疗色，暴击加感叹号，全部溢出不出数字，目标生命取 target_hp_after；护盾条、被净化提示待做）
    - [ ] 敌方危险区域、友方治疗区域、自身状态用不同的形状语法；非关键的友方特效默认降低不透明度
    - [ ] 药品键：共享冷却显示（2026-12-08 背包部分已做：`StackView.cooldown_group` 接上，按冷却列表 `group:<组名>` 取服务端到期时刻，背包格转圈遮罩加剩余秒数，冷却中“使用”禁用写剩余秒数、双击不发；HUD 药品位待做）
  - 实现：
    - [ ] 技能区按门派与当前装配渲染；药品位启用
    - [ ] 区域效果（毒雾、生息阵、风缚场、剑阵）的地面表现，范围取服务端数值
  - 完成标准：测试通过；四个门派各 8 个技能都能在界面上指向并释放；世界模块仍不超过 350 KB

- [ ] **P2-C13 掉落物显示与拾取**（S；依赖 P2-C01）
  - 依据：`04_ux/02`§4.2 的 UI-HUD-004、§6.2；`02_requirements/15`§6.4；`03_content/03`§7 末条；FR-LOOT-002、FR-LOOT-003
  - 测试先行（vitest）：
    - [ ] 地面掉落显示品阶（光柱高度加名称标签，不只靠颜色）、归属标记、保护剩余时间、总剩余时间
    - [ ] 靠近时出现拾取列表：单取、全取；不属于自己且在保护期内的条目禁用
    - [ ] 背包满时拾取按钮禁用并说明；高价值归属物到期前的强提示
    - [ ] 被别人先拾取：条目消失并提示“已被拾取”，不显示自己得到
    - [ ] 自动拾取按设置里的品类与最低品阶规则发拾取命令，仍由服务端判定
  - 实现：
    - [ ] 掉落物精灵与标签；UI-HUD-004 拾取列表
  - 完成标准：测试通过；试玩清单“归属保护”“背包满”两步可完成
  - 进展（2026-12-02，不依赖合同的外壳）：`web/src/app/panels/loot/` 拾取列表（UI-HUD-004）：`loot-model.ts` 只吃服务端给的事实（归属自己、他人、无归属，保护到期与总到期都是绝对时刻，高价值、风险魂由服务端标），倒计时用注入的“现在”；他人保护中的条目禁用并写明还要几秒，背包满时单取与全取都禁用并说明（地面物不转邮件、到期即消失），已到期的不显示；高价值归属物到期前强提示（提前量 `loot-config.json` 的 `urgentWarnMs`，取 15 §6.4 的 30 秒，待服务端下发）；单取 `onPick(dropId, request_id)`、全取 `onPickAll(dropIds, request_id)` 走 `ui/Button` 的请求锁，连点只发一条，在途条目显示等待；被别人先拾取时条目消失、只提示“XX 已被拾取”（`noticeOf`，成功不在列表提示）。HUD 新增临时格 `loot-list`（右下，240×380，不压任何元素、不进中央 60%，格子放行指针、列表本身拦住）与白名单元素 `loot`，`Hud` 新增可选 `loot`。自动拾取：设置窗口“操作”分类加 `auto_pick` 总开关、装备／兽魂／材料三个品类、最低品阶（按账号同步，15 §12 末段），`autoPickOf` 把设置值换成规则，`autoPickTargets` 按品类、最低品阶、此刻能否拾取、是否在途挑出要发的拾取意图，仍由服务端判定。世界层 `world/scene/loot-labels.ts`（纯函数）与 `loot-layer.ts`：地面圈加光柱，光柱高度按品阶（`render-config.json` 的 `loot`），光柱顶上屏幕大小固定的标签：名称（品阶色取 tokens 的 `--q-*`）、归属标记（自己实心圆、他人空心方，加文字）、保护剩余、总剩余，挨得近的标签错开；`SessionDeps.loot` 可选，给了才画。技能表现试验页 `#/dev/fx?loot=1` 放六件示例掉落；样张页 `loot` 五态；整屏预览 `#/dev/screens?s=hud&loot=near|full|taken`。世界分包 264.9→266.0 KB，HUD 分包 12.5→14.8 KB。设计缺口（交总指挥）：自动拾取默认值（先按全开、凡品起）、拾取范围、全取一次请求还是逐件、“风险魂”的含义与是否参与自动拾取、被别人拾取与自然到期的区分来源。待合同：地面掉落快照与增量字段、拾取命令（request_id、结果五种）、背包满状态、高价值标记与强提示提前量、自动拾取设置的账号视图与提交；待世界接线：真实掉落进世界层、按距离挑出附近掉落给 HUD、自动拾取在世界循环里发意图、点地上掉落拾取。2026-12-02 按总指挥意见与裁决（DEC-2026-160，ISS-212–220）修改：世界层掉落名称按屏幕像素 16 号、第二行 14 号（测试检查不低于 14），名称加深色底衬；第二行（归属、保护、剩余）平时不显示，只在鼠标悬停（会话记录指针位置，`hoveredLoot` 判定光柱与标签竖条）、选中（`frame` 的 focusId，世界接线时给）或自己的高价值物快到期时显示；“s”改为“秒”，走文案表；拾取列表每条压成两行（第一行品阶标记、名称、数量、品阶、绑定、风险魂；第二行归属与状态、剩余），保护剩余只对他人的掉落显示，背包满由顶部横幅说明、行里不重复，完整原因在行的悬停提示里；列表格宽 240 不变（再宽会进中央 60% 区域）

- [ ] **P2-C14 山海城、黑水泽与跨图加载；NPC 显示与交互**（M；依赖 P2-D05、P2-D06）
  - 依据：`03_content/10`§2.1、§3.2、§3.6、§6；`02_requirements/24`§4；`02_requirements/15`§8；`04_ux/01`§6.1；FR-MAP-001、FR-NPC-001、NFR-PERF-006
  - 测试先行（vitest）：
    - [ ] 跨图：卸载旧地图资源、加载新地图资源、应用新快照；加载失败时回到角色选择并显示恢复入口
    - [ ] 地图资源按地图分包，进入时才加载
    - [ ] NPC 头顶显示服务图标；点 NPC 寻路到交互距离后打开对应服务菜单；NPC 有多项服务时列出菜单
    - [ ] 服务不可用（战斗中、未解锁）时菜单项禁用并说明
    - [x] 安全区内技能键禁用并显示“安全区”（2026-12-08：攻击技能按服务端口径禁用，自身增益与位移照常可用）
    - [ ] 深泽区地表有可辨认的表现，进入时显示减速状态图标
  - 实现：
    - [ ] 山海城、黑水泽白盒场景；青丘外围补上精英点、妖王场地、地标、区域出口的表现
    - [ ] NPC 精灵（占位）与交互
  - 完成标准：测试通过；三张地图互相跨图各 10 次无资源泄漏（显示对象数量回到基线）
  - 2026-12-14：D06 实机看过，6 名 NPC 名牌、悬停、点击走近开菜单都正常。12-10 第二轮点白砚，面板停在“加载中”；今天远近连点十几次都在 100 ms 内收到回复，没能复现，已请后端查服务端是否有不回包的情况。客户端先给打开请求加 5 秒超时（`npc-config.json` 的 `openTimeoutMs`），超时显示“没有收到回应，请重试”和重试按钮，不再一直停在加载中。

- [ ] **P2-C15 精英与妖王的预警表现、首领目标框与归属提示**（M；依赖 P2-C12）
  - 依据：`04_ux/02`§4.2 的 UI-HUD-002、UI-HUD-005、§5.1 末句、§10；`02_requirements/09`§3.3；`02_requirements/10`§5、§7；`03_content/03`§7；`06_data/03`§4 的 `combat.telegraph.visible`；FR-BOSS-001、FR-BOSS-002、FR-CBT-003、NFR-UX-004
  - 测试先行（vitest）：
    - [ ] 精英与妖王预警：地面轮廓加方向或倒计时；毒域、火域、治疗区域用不同的边缘形状，不只靠颜色
    - [ ] 预警不被怪物模型、伤害数字、队友特效完全盖住（层级断言）
    - [ ] 妖王战时上方目标区替换为首领条：生命、阶段标记（70%、35%）、当前施放的技能名
    - [ ] 阶段切换提示不超过 1 秒，不用全屏白闪
    - [ ] 归属与贡献提示：自己是否有资格、没有资格的原因
    - [ ] 稀有怪的异种词缀在名称旁显示识别标记
    - [ ] 每次预警实际渲染后上报 `combat.telegraph.visible`
  - 实现：
    - [ ] UI-HUD-005 的首领部分；UI-HUD-002 增加层级、归属保护、词缀显示
  - 完成标准：测试通过；试玩清单“打精英”“打九尾狐王”两步里预警与实际命中范围一致

- [ ] **P2-C16 试玩清单的端到端脚本与包体积检查**（M；依赖 P2-C11、P2-C15、P2-D13）
  - 依据：`docs/tasks/README.md`§5；`docs/tasks/P2/README.md`“试玩清单”；`04_ux/02`§13 第 2、3、10 条；NFR-MAINT-004
  - 测试先行：
    - [ ] `e2e/p2/`：Playwright 脚本覆盖试玩清单全部步骤；需要加速的地方调 GM 接口（给修为、设节点、刷指定怪）
    - [ ] 资产断言一律读服务端：脚本通过 GM 的只读查询核对背包、灵石、修为，不只看界面
    - [ ] “任何资产操作重复点击 100 次只产生一个结果”：对购买、出售、穿戴、拾取、提交任务各跑一次
    - [ ] “断线重连不出现资产为 0、按钮假成功或冷却刷新”
    - [ ] 四个门派各跑一遍“建角到炼气中期”的短脚本
  - 实现：
    - [ ] 各面板的包体积断言接入 `make check`
    - [ ] P1 的端到端脚本按新流程（进入世界先走教学）更新
  - 完成标准：`make e2e` 在开发机部署的版本上通过；包体积检查通过

- [x] **P2-C20 窗口规格第 9 条：聊天框调尺寸**（S；总指挥 2026-12-16 补登，见 P2 README“合同变更”）
  - 依据：`web/src/ui/WINDOW_SPEC.md` 第 9 条
  - 测试先行（vitest）：`chat-size.test.ts`（范围：最小 300×120，最大不超过屏宽 40%、屏高 50% 且右缘不进快捷栏底座；拖上边、右边、右上角；按角色存取、内容损坏时当作没存过）、`chat-resize.test.tsx`（三个把手、松手才存）、`Hud.test.tsx`（存过的尺寸定格子宽高，浏览器窗口缩小时收回）
  - 完成：8334a9cf；页签固定宽度靠左排随后补上。鼠标不在聊天框上时背景淡到半透明
  - 完成标准：测试通过；1920 截图经总指挥确认（2026-12-16）

- [ ] **P2-C21 资源发布（客户端）：资源包根地址可配、按序列帧帧表播放、皮肤清单覆盖**（M；用户 2026-12-16 要求，总指挥派，见 P2 README“合同变更”）
  - 依据：`docs/architecture/assets.md` §4–§6
  - 测试先行（vitest）：`pack-config.test.ts`（默认同域 packs/、桶地址补斜杠、不合法地址退回默认、皮肤名校验）、`skin.test.ts`（同 ID 覆盖且路径相对皮肤目录、基础清单没有的 ID 不加、皮肤清单读不到或不合格用基础清单只上报）、`atlas-sprite.test.ts`（识别帧表、校验、动作名映射、方向行按 directions 对上、缺的动作不生成、run 优先于 walk、stride_m 按移动速度定跑动周期）、`action-timeline.test.ts`（hit_frame：挥出那一刻显示命中帧）（`qmj-dev.ts` 及其测试已随主角正式序列帧接入删除）
  - 实现：`index.html` 的 `meta shj-pack-base`、`meta shj-skin`，部署时改这两行不用重新构建；各加载器共用一次清单读取（`runtime.ts` `sharedManifest`）；图片匿名跨域；精灵加载器认帧表（有 `cell` 与 `directions` 的 json），QMJ 开发预览改读图集旁的帧表，走同一条路
  - 待验收：狐灵 `MON_M101_DEFAULT_SPRITE_V001` 图集随后端管线进资源包后，测试机上 8 方向待机、走路、攻击截图给总指挥

- [ ] **P2-C22 任务日志的手动置顶按钮**（S；依赖后端 P2-B13c；总指挥 2026-12-25 批准，合同变更见 P2 README 7c581a09）
  - 依据：P2 README“合同变更”中的任务手动置顶条目；`04_ux/02` UI-QUEST 相关屏
  - 测试先行（vitest）：任务日志与详情里的置顶、取消置顶、上移下移只发设置置顶顺序的意图，置顶顺序以服务端下发的 track_order 为准；满 8 条时置顶按钮禁用并说明；请求中、被拒（错误码文案）两种状态
  - 实现：接 B13c 的上行命令（字段待后端发来）；HUD 追踪栏照旧按 tracked、track_order 显示
  - 完成标准：测试通过；1920 截图给总指挥

## 风险备注

- 2026-12-02（P1-C14 包体积检查）：账号会话分包（session）7.2 KB，上限 7.7 KB，只剩 0.5 KB。本阶段凡是往登录、选角、进世界流程里加东西的任务（新手引导入口、教学进入、设置的账号项等），开工前先复核这个分包的余量，必要时先拆分包，不能直接抬上限（总指挥 2026-12-02）。
- 2026-12-02（P2-S01 错误码文案）：66 条新错误码文案进了首屏文案表，首屏 60.0 → 62.2 KB（目标 80）。首屏到 70 KB 之前，把资产类与世界类错误文案（`loc.err.asset_*`、`bag_*`、`loot_*`、`recall_*`、`shop_*`、`teleport_*` 等）挪进懒加载的文案表，首屏只留登录、选角相关的（总指挥 2026-12-02）。
- 2026-12-02（界面上线标准重做：登录、注册、选角、建角布局骨架）：按 `UI_QUALITY_BAR.md` 第 2 节重做四个页面，用 CSS 搭骨架，概念图到后再对齐风格。区服列表、公告、协议版本号目前是假数据（`web/src/app/account/login-data.ts`，`LoginScreen` 的 `servers`、`announcements`、`agreementVersion` 属性可注入），P2-B18 字段号登记后替换；注册请求还没带“已接受的协议版本号”（表单已收集，`LoginSubmit.agreementVersion`），待协议字段与新错误码文案到位后接。建角的“随机名”字池是占位（文案表 `zh-CN-account.ts`），正式名字库由设计或配置给后替换。新增通用控件：勾选框 `Checkbox`、主按钮尺寸 `size="hero"` 与快捷键标注 `hotkey`，已进样张页。

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|
| 2026-12-02 | 后端主持人（DEC-2026-171⑤） | 新错误码与文案键不再卡顺序：后端可先推新错误码；客户端遇缺中文的错误码显示通用文案；`web/src/i18n/errors.test.ts` 对缺键改为只报警告、不判失败（请前端改测试），前端随后补中文 | 已完成（2026-12-08：`errors.test.ts` 缺中文的错误码只 `console.warn` 列出、不判失败，界面落到通用文案 `loc.err.unknown`；已有文案仍检查非空、互不相同） |
| 2026-12-08 | D 线（P2-D06 青丘驿 NPC） | **新文案键，请补进文案表**。NPC 名称 `loc.npc.<npc_id 去掉 npc_ 前缀>.name`：loc.npc.qh_01.name 陆沉舟（引路人）、qh_02 白砚（守碑人）、qh_03 顾长林（猎户）、qh_05 程鹤（驿卒）、qh_06 程掌柜（驿商）、qh_07 祁小锤（炼器学徒）。服务名 `loc.npc.svc.<service_id>` 与拒绝原因 `loc.npc.error.<service_id>`，service_id：svc_qh_01_quest 任务、svc_qh_02_soul_repair 兽魂维修（未开放）、svc_qh_03_shop 基础补给、svc_qh_05_quest 任务、svc_qh_05_transport 区域传送、svc_qh_06_warehouse 仓库、svc_qh_06_market 市场（未开放）、svc_qh_06_buyback 出售与回购、svc_qh_07_forge 炼器（未开放）、svc_qh_07_shop 青石砂补差。商品名 `loc.npc.offer.<offer_id>`：offer_qh_hp_t1、offer_qh_mp_t1、offer_qh_return、offer_qh_flare、offer_qh_ref_lq（物品本身名取 `loc.item.*`）。参数集 `loc.param.npc_shop_v1.name`。另：`npc/shops` 加了可选列 `open`，false 的服务不显示入口 | 待前端 |
| 2026-12-01 | 总指挥（P1-C19 验收意见⑤） | 小地图从“几个圆与色块”做成可读的地图：按烘焙产物画地形底图（地表材质层、阻挡轮廓），自身标记带朝向；与第 148 行“营地、界碑、区域出口、任务目标标记”一起做 | 底图部分已完成（2026-12-02，总指挥提前到 P2 骨架之前）：地形底图取烘焙产物 `ground` 层（默认材质铺满、区域填色、路线按宽度描边，路线最小宽度 `pathMinRatio`）与阻挡轮廓，材质色 `--world-mat-*`；营地虚线圈、刷怪带半透明圆、怪物菱形、玩家方块、自己的朝向箭头（取本地预测朝向）共用一套样式，小地图框内地图下方两行图例；只用已有烘焙数据，未新增协议。界碑、区域出口、任务目标标记随第 148 行的任务做 |
| 2026-12-02 | 总指挥（P2-S01 协议合同） | **五项合同待办已进协议，请按字段号对齐并删掉占位配置**。①ISS-189 本步可见 HUD 元素：`TutorialStep.hud_elements = 9`（repeated string，取值即 `hud-elements.ts` 的 12 个 ID；只对 `mode = TUTORIAL_MODE_FORCED` 生效），步骤其余字段 `flow_id 1、step_id 2、mode 3、index 4、total 5、title_key 6、hint_key 7、highlights 8`；更新走 `WorldEvent.tutorial_step_update = 26`（`TutorialStepUpdate{flow_id 1, step 2（不填＝流程结束）, skip_offer 3（不填＝不能跳过）}`），重连当前值在 `SelfState.tutorial = 35`；`tutorial-placeholder.json` 可删。②ISS-192 跳过获得清单：`TutorialSkipOffer.grants = 1` → `RewardGrant{name_key 1, amount 2（int64，JSON 为字符串）, bound 3, ref_id 4}`（`common_types.proto`），跳过命令是资产命令 `AssetCommand.tutorial_skip = 36`（`TutorialSkip{flow_id 1}`），结果 `AssetCommandResult.grants = 8` 同形。③ISS-195 坐标口径：`TutorialHighlight` 是 oneof `{hud 1: TutorialHudHighlight{element 1, offset_x_px 2, offset_y_px 3}, move 2: TutorialMoveHint{}, world 3: TutorialWorldMarker{marker_id 1, position 2（Vec2 整数毫米，占位里的米 ×1000）, radius_mm 3}}`。④ISS-197 回城：上行 `Envelope.recall_start = 109`（`RecallStart{}`）、`Envelope.recall_cancel = 110`（`RecallCancel{}`，Esc 或再按回城键时发；读条中移动由服务端判中断，不必发）；下行 `WorldEvent.channel_started = 20`（`ChannelStarted{entity_id 1, kind 2, channel_id 3, started_at_unix_ms 4, ends_at_unix_ms 5, item_id 6, request_id 7}`）、`channel_interrupted = 21`（`{entity_id 1, channel_id 2, reason 3, cooldown_ready_at_unix_ms 4, kind 5}`，`ChannelInterruptReason` DAMAGE 1、MOVE 2、CAST 3、CANCEL 4、CONTROL 5、DEATH 6、MAP_CHANGE 7，前四个对应 `RECALL_INTERRUPTS`）、`channel_completed = 22`（`{…, cooldown_ready_at_unix_ms 4}`），跨图走 `Envelope.map_transfer_notice = 204` 后接 `WorldSnapshot(MAP_CHANGE)`；冷却当前值 `SelfState.recall_ready_at_unix_ms = 31`、进行中读条 `SelfState.channel = 32`。⑤ISS-209 再次验证身份：`AccountService.ReverifyIdentity`（`POST /shj.v1.AccountService/ReverifyIdentity`；`ReverifyIdentityRequest{request_id 1, password 2, purpose 3（REVERIFY_PURPOSE_DELETE_CHARACTER = 1）, character_id 4, device_id 5}` → `ReverifyIdentityResponse{reverify_token 1, expires_at_unix_ms 2}`），删除时 `DeleteCharacterRequest{request_id 1, character_id 2, confirm_name 3, reverify_token 4}` → `DeleteCharacterResponse{lifecycle 1}`；令牌缺失或失效回 `AUTH_REVERIFY_REQUIRED`（2020）。同组还有 `ListCharacterLifecycles`（`CharacterLifecycle{character_id 1, state 2, purge_at_unix_ms 3, restore_block 4, deleted_at_unix_ms 5}`，选角页与 `ListCharacters` 并行取，按 character_id 对应）、`GetCharacterDeleteView`（响应 `{view 1: CharacterDeleteView{character_id 1, name 2, recycle_days 3, blocks 4, quota 5: DeleteQuota{used 1, limit 2, window_days 3, next_available_at_unix_ms 4}, notices 6}}`，`DeleteBlockReason` SECT_LEADER 1、BOUNTY 2、VEIN_ROSTER 3、ONLINE 4、QUOTA 5 对应 `DELETE_BLOCKS`，`DeleteNotice` MARKET_ESCROW 1、DIVIDEND 2）、`RestoreCharacter`（`{request_id 1, character_id 2}` → `{lifecycle 1, character 2}`，`RestoreBlockReason.NO_SLOT = 1`）。**其他**：ISS-179 回位中 `EntityAppearance.flags = 17`（`EntityFlag.ENTITY_FLAG_RETURNING = 1`）、变化 `WorldEvent.entity_flags_changed = 27`；地面掉落 `WorldSnapshot.ground_drops = 9`、`WorldEvent.ground_drop_upsert = 16`/`ground_drop_removed = 17`（`GroundDrop{drop_id 1, kind 2, template_id 3, name_key 4, quality_id 5, position 6, protected_until_unix_ms 7, expires_at_unix_ms 8, state 9, owned_by_you 10, amount 11, bound 12, source_entity_id 13, owner 14: GroundDropOwner{kind 1（NONE 1、ENTITY 2、PARTY 3）, entity_id 2, party_id 3}, high_value 15, risk_soul 16（ISS-214，服务端给，只影响显示）, expiry_warning_lead_ms 17（ISS-218，可选，0＝用客户端配置 30 秒）}`，DEC-2026-160①③）；拾取 `Envelope.pickup_request = 108`，`PickupRequest{drop_ids 1}`（repeated：单件或“全取”一组，一个 request_id，ISS-216），结果一条 `AssetCommandResult`（operation = PICKUP）里逐件 `pickups = 10` → `PickupItemResult{drop_id 1, result 2, error_code 3}`，`LOOT_ALREADY_PICKED`（1042）即 taken、只对它提示“已被拾取”，`LOOT_EXPIRED`（1045）即自然到期、不提示（ISS-217）；拾取距离服务端判定（ISS-215）；资产命令 `Envelope.asset_command = 1000`、结果 `asset_command_result = 1100`（资产命令被拒不回 ErrorReply）、查询 `asset_result_query = 1001`/`asset_result_query_reply = 1101`、视图 `asset_view_request = 1002`/`asset_view_sync = 1102`；回购上限 `BuybackView{count 2, limit 3}`，出售回执 `AssetCommandResult.buyback_evicted = 9`（DEC-2026-155）；任务追踪 `WorldEvent.quest_tracker_update = 25`、当前值 `SelfState.quests = 34`；修为 `cultivation_changed = 23`、`realm_node_changed = 24`、`SelfState.cultivation = 33`。**需要前端做的**：（a）P2-S01 新增 66 个错误码的文案键已登记在 `zh-CN.ts`（为保持“错误码全覆盖”测试通过，合同提交里写了占位措辞，见 P2-S01 注释下的一段），请按界面口径改定措辞；另外 `web/src/i18n/errors.ts` 改为按约定由错误码名得出键（`loc.err.<小写名>`），不再逐条手写表：逐条表让登录前必下的 session 分包超了预算（8.5 KB > 7.7 KB），改后 6.9 KB，`errors.test.ts` 原样通过；如不认同请提出；（b）账号手写编解码（`account-json.ts`）与金样例：`ListCharacterLifecycles`、`GetCharacterDeleteView`、`ReverifyIdentity`、`DeleteCharacter`、`RestoreCharacter` 五对消息还没进金样例（进了会让现有“每个样例类型都有字段表”测试失败），前端加字段表时请同时登记，由合同任务在 `server/internal/gen/protogolden` 补样例；新枚举（`CharacterLifecycleState`、`DeleteBlockReason`、`DeleteNotice`、`RestoreBlockReason`、`ReverifyPurpose`）需要进 `web/scripts/gen-proto-enums.ts` 的 `SOURCES` 时一并处理。（c）对照上方“S01 接线清单”，本次**未覆盖**、需后续合同补的：商店视图（商品、价格版本、限购剩余、出售单价与阻止原因、合并堆叠标记）、传送目的地视图（发现、费用、禁止状态）、物品对比差值与推荐、教学单项跳过与重看命令及帮助列表视图、自动拾取设置的账号项（可先用 `SettingsWrite` 的键值写，键名待定）；回位状态位对应界面即 `EntityFlag.RETURNING` | 待处理 |
| 2026-12-02 | 总指挥（P2-S07 协议补充，补上 S01“本次未覆盖”） | **字段一览**（编号取自 `asset_views.proto`、`world_progress.proto`；不加错误码，不需要新增文案键；全部是服务端算好的值，客户端只显示）。**信封**：上行 `Envelope.shop_view_request = 1003`、`shop_sell_preview_request = 1004`、`teleport_destinations_request = 1005`、`item_compare_request = 1006`，下行 `shop_view = 1103`、`shop_sell_preview = 1104`、`teleport_destinations_view = 1105`、`item_compare_reply = 1106`（回复的 request_id 原样带回；失败回 `ErrorReply`）；教学上行 `tutorial_skip_item = 111`、`tutorial_replay = 112`、`tutorial_help_request = 113`，下行 `tutorial_command_receipt = 205`、`tutorial_help_list = 206`。**①商店（P2-C07）**：`ShopViewRequest{shop_id 1, npc_entity_id 2}` → `ShopView{shop_id 1, npc_entity_id 2, access 3（ShopAccess：OK 1、RED_NAME_DENIED 2、GRAY_NAME_LIMITED 3、NPC_UNAVAILABLE 4）, sin_value 4, offers 5, buyback 6: BuybackView{entries 1, count 2, limit 3}, buyback_items 7, buyback_stacks 8, recent_purchases 9, config_hash 10}`；`ShopOffer{offer_id 1, offer_version 2, template_id 3, name_key 4, quality_id 5, binding 6, unit_price 7, currency_id 8, stackable 9, max_stack 10, purchase_limit 11（optional，缺＝不限购）, purchased 12, limit_scope 13（CHARACTER 1、ACCOUNT 2）, reset_at_unix_ms 14, stock 15（optional，缺＝不限库存）, max_quantity 16, max_quantity_reason 17（NONE 1、BAG_SPACE 2、WALLET 3、LIMIT_REMAINING 4、STOCK 5）, merges_into_stack 18（并入已有堆叠，购买确认页提示“不再支持快捷撤销”）, available 19, unavailable_error_code 20}`；`ShopBuy.expected_price = unit_price × quantity`；`ShopPurchaseRecord{purchase_request_id 1（即 `ShopBuyUndo.purchase_request_id`）, offer_id 2, quantity 3, total_price 4, currency_id 5, purchased_at_unix_ms 6, undo_until_unix_ms 7, undoable 8, undo_block_error_code 9}`。出售：`ShopSellPreviewRequest{items 1: ItemAmount[], npc_entity_id 2}` → `ShopSellPreview{lines 1: ShopSellLine{item_id 1, amount 2, unit_price 3, subtotal 4, block_reason 5（SellBlockReason：QUEST_ITEM 1、TEST_MARKED 2、LOCKED 3、EQUIPPED 4、PENDING 5、NOT_BUYABLE 6）}, total 2（即 `ShopSell.expected_total`）, currency_id 3, sellable 4, buyback_count 5, buyback_limit 6, evict_count 7（> 0 时显示“将挤掉最早 N 条回购”确认项，DEC-2026-155）, config_hash 8}`。**②传送（P2-C10）**：`TeleportDestinationsRequest{npc_entity_id 1}`（世界地图界碑发起填 0）→ `TeleportDestinationsView{destinations 1, npc_entity_id 2, config_hash 3}`；`TeleportDestination{destination_id 1（即 `Teleport.destination_id`）, name_key 2, region_id 3, discovered 4, cost 5（即 `Teleport.expected_price`）, currency_id 6, risk_id 7, block_reason 8}`，`TeleportBlockReason`：NONE 1、NOT_DISCOVERED 2（优先，未发现时必为它）、IN_COMBAT 3、RED_NAME 4、GRAY_NAME 5、CAVE 6、EXTRACTING 7、CARRYING_SETTLEMENT_LOOT 8、MATCH 9、ESCORT 10、TRADE 11、MAP_CLOSING 12；命令被拒时 NOT_DISCOVERED 对应 `TELEPORT_NOT_DISCOVERED`，其余对应 `TELEPORT_FORBIDDEN`；预计加载 P2 不显示，协议不带。**③物品对比（P2-C02、P2-C04）**：`ItemCompareRequest{item_id 1}` → `ItemCompareReply{item_id 1, equippable 2, entries 3, block_error_code 4（EQUIP_REQUIREMENT_UNMET、EQUIP_SLOT_MISMATCH 等）, panel_version 5（旧于已有 `AttributesSync.panel_version` 的回复丢弃）}`；`ItemCompareEntry{equip_slot 1, equipped_instance_id 2（空位为空串，详情在 `AssetViewSync.items`）, deltas 3: StatEntry[]（新值减旧值，只列有变化的属性，单位同 `StatEntry`）, verdict 4（CompareVerdict：BETTER 1、WORSE 2、MIXED 3、EQUAL 4、EMPTY_SLOT 5）}`；戒指等多位部位有多条。客户端不算差值、不判好坏，只按 verdict 与 deltas 显示。**④教学（P2-C09）**：`TutorialSkipItem{flow_id 1}`（只对 `TUTORIAL_MODE_OPTIONAL` 流程；FORCED 回 `QUEST_TUTORIAL_SKIP_NOT_ALLOWED`）、`TutorialReplay{flow_id 1}`（受理后第一步经 `TutorialStepUpdate` 下发）、`TutorialHelpRequest{}`；回执 `TutorialCommandReceipt{flow_id 1, kind 2（SKIP_ITEM 1、REPLAY 2）, accepted 3, error_code 4}`；帮助列表 `TutorialHelpList{entries 1}`，`TutorialHelpEntry{flow_id 1, title_key 2, mode 3, state 4（TutorialFlowState：LOCKED 1、AVAILABLE 2、IN_PROGRESS 3、COMPLETED 4、SKIPPED 5）, unlock_hint_key 5, can_skip 6, can_replay 7, finished_at_unix_ms 8}`；单项跳过与重看不发放物品，不走资产信封，信封 request_id 是幂等键；整套一键跳过仍是 `AssetCommand.tutorial_skip`。**⑤自动拾取设置（P2-C13）**：账号同步设置，走 `SettingsWrite.values` 的 `SettingValue.key`：`auto_pickup_enabled`（bool，总开关）、`auto_pickup_equipment`、`auto_pickup_soul`、`auto_pickup_material`（bool，三类）、`auto_pickup_min_quality`（string，品阶 ID）；服务端在 `SettingsView` 缺键时补默认（总开关开、三类开、凡品起，DEC-2026-160①）。**需要前端做的**：无阻塞项，本合同提交没有改 `web/`（只有 `web/src/gen/**` 生成物随 `make gen` 变化）。可选：新增枚举（`ShopAccess`、`LimitScope`、`QuantityCapReason`、`SellBlockReason`、`TeleportBlockReason`、`CompareVerdict`、`TutorialFlowState`、`TutorialCommandKind`、`AutoPickupSettingKey`）需要进 `web/src/protocol/enums.ts` 时，把 `asset_views.proto` 加进 `web/scripts/gen-proto-enums.ts` 的 `SOURCES` 并重生成；本次未改。接线清单（上方）里 C02、C07、C09、C10、C13 对应项照此对齐 | 待处理 |
| 2026-12-02 | 合同任务（P2-S07b 资产视图补充，补前端报告的缺口） | **字段一览**（全部只增；编号取自 `asset.proto`、`asset_types.proto`、`errors.proto`）。**a) 品阶与品类**：`StackView.quality_id = 12`（品阶 ID，同 `ItemInstanceView.quality_id`，无品阶为空串）、`StackView.category = 13`（`StackCategory`：MATERIAL 1、CONSUMABLE 2、QUEST_ITEM 3，与 `item_templates.category` 对齐；不认识的值按材料显示）；`ItemInstanceView.item_class = 27`（`ItemClass`：EQUIPMENT 1、BEAST_SOUL 2；兽魂实例 `slot_id` 为空，不走装备对比）。**b) 容量来源**：`ContainerView.capacity_sources = 6`（`CapacitySource{kind 1: CapacitySourceKind（BASE 1、REALM_BREAKTHROUGH 2、PAID_CONVENIENCE 3）, slots 2}`，各项之和等于 `capacity`；穿戴位与任务容器为空）、`ContainerView.next_expansion = 7`（`NextExpansion{kind 1: ExpansionKind（REALM_BREAKTHROUGH 1、PAID_CONVENIENCE 2）, node 2（境界节点，付费为 0）, bonus_slots 3（突破加格数；付费为剩余可买格数）}`，没有后续扩容时不填）、`ContainerView.capacity_limit = 8`（含付费的总上限，0＝不适用）。**c) 整份视图**：`AssetViewSync.kinds_included = 13`（`full = true` 时本消息整体替换的种类，列出的种类必须完整，没列出的保持原样；`CONTAINERS` 必含五个容器 BAG、QUEST_BAG、EQUIPPED、CHAR_WAREHOUSE、ACCOUNT_WAREHOUSE，空容器也列；`WALLETS` 每币种一条；`BUYBACK`、`PENDING_CLAIMS`、`SETTINGS` 对应字段必填；`PENDING_MARKS` 的 `pending` 为全部进行中命令）；`AssetViewSync.pending_cleared = 12`（repeated string，已结束命令的 request_id，客户端删掉对应待处理标记；增量里的 `pending` 只加不删，清除只走这里；命令结果的 `views` 同样适用）。**d) 请求未知**：`AssetResultQueryReply.error_code = 4`；状态 `NOT_FOUND` 仍是唯一的状态分支（可用同一 request_id 重发），同时 `error_code = ASSET_REQUEST_UNKNOWN`（2110，资产：不变；当且仅当状态 NOT_FOUND，其余状态为 UNSPECIFIED；不出现在 `AssetCommandResult.error_code`）。**需要前端做的**：①新错误码 `ASSET_REQUEST_UNKNOWN` 需要文案键 `loc.err.asset_request_unknown`（按 `errors.ts` 约定由码名得出），`errors.test.ts`“覆盖 errors.proto 的全部错误码”在补上之前会失败（合同任务按约定不写文案）；建议措辞方向：“命令没有送达服务器，可以再试一次”，措辞与归入哪个文案表由前端定（`asset_*` 类按 2026-12-02 约定应进懒加载表）；②可选：新枚举（`StackCategory`、`ItemClass`、`CapacitySourceKind`、`ExpansionKind`）需要进 `enums.ts` 时重跑 `gen-proto-enums.ts`（`asset_types.proto` 已在 SOURCES 则自动带出）；③接线：背包容量提示用 `capacity_sources` 与 `next_expansion`，重连整份视图按 `kinds_included` 替换并以 `pending_cleared` 清标记，结果查询收到 `NOT_FOUND` 走“可重发”分支 | 待处理 |
| 2026-12-02 | D 线（P2-S02 配置 Schema） | **教学 HUD 元素清单两边要一致**：`data/schema/quest/tutorial_steps.schema.yaml` 的 `hud_elements` 是封闭枚举，取值就是 `world_progress.proto` 注释与客户端 `hud-elements.ts` 的 12 个 ID（self、self-status、safe-zone、quest-tracker、target、target-cycle、minimap、settings、recall、net、skill-basic、skills）。C 线增删 HUD 元素时在本表登记，D 线同一提交里改 Schema 枚举（或 C 线先给一个导出清单，D 线加对照测试，像 fx 键那样）。另：自动拾取默认值与各设置项默认值在 `ux/settings` 表里按 `default_is_placeholder=true` 占位（ISS-206、ISS-212），服务端补缺键默认值取这张表，客户端不必再写死；摇杆、分辨率等 P2 不做的设置项不进表 | 待处理 |
| 2026-12-02 | 合同任务（P2-S07c 仓库不可存入、属性明细、商店补充、清标记） | **字段一览**（全部只增；不加错误码，不需要新增文案键；全是服务端算好的值，客户端只显示）。**①不可存入（ISS-228，P2-C03）**：`ItemInstanceView.store_blocks = 28`、`StackView.store_blocks = 14`（repeated `StoreBlock{target 1: ContainerKind（只会是 CHAR_WAREHOUSE、ACCOUNT_WAREHOUSE）, reason 2: StoreBlockReason}`，`StoreBlockReason`：EQUIPPED 1、ESCROW 2、QUEST_OCCUPIED 3、RISK_LOCKED 4、FROZEN 5、CHARACTER_BOUND 6（只在 target = ACCOUNT_WAREHOUSE 出现））。**没有对应 target 的条目就是可存**；客户端不再按角色绑定字段推断，按 target 取当前窗口对应仓库的条目；同一目标至多一条，多个原因按枚举数值小者。**②属性明细（ISS-229，P2-C05）**：上行 `Envelope.attribute_detail_request = 114`（`AttributeDetailRequest{subscribe 1}`，打开角色窗口发 true，关闭发 false），下行 `Envelope.attribute_detail_view = 207`（`AttributeDetailView{attributes 1: AttributeDetail[], panel_version 2}`）；首次回复带信封 request_id，订阅期间每次属性重算（同一次 `AttributesSync`）后服务端再推一份完整列表（request_id 为空），客户端整体替换，丢弃比已有 `panel_version` 旧的。`AttributeDetail{stat_id 1, value 2（已截断的有效值，单位同 StatEntry）, permanent_cap 3（optional，缺＝无永久上限）, combat_cap 4（optional，缺＝无战斗上限）, overflow 5（被截断总量）, sources 6: AttributeSource[]}`；`AttributeSource{group 1: AttributeSourceGroup（BASE 1、EQUIPMENT 2、MANUAL 3、BEAST_SOUL 4、REALM 5、SET 6、TEMPORARY 7、OTHER 8；不认识的按 OTHER）, source_id 2, raw_value 3, effective_value 4, overflow 5, cap_version 6}`，各来源 `effective_value` 之和等于 `value`；面板“当前有效值/上限”默认用永久上限，战斗中用战斗上限，溢出显示为来源明细里的灰色行（05§10.5），客户端不判断上限。**③商店（ISS-240–243，P2-C07）**：`BuybackEntry.buyable = 7`、`block_error_code = 8`（ErrorCode：WALLET_INSUFFICIENT、BAG_FULL、SHOP_BUYBACK_EXPIRED 等，`buyable = true` 时为 UNSPECIFIED）；`BuybackView.near_full = 4`（count + 1 > limit，再卖一件就挤掉最早回购，服务端算）；`ShopOffer.limit_period = 21`（`LimitPeriod`：DAILY 1、WEEKLY 2、MONTHLY 3、PERMANENT 4，显示“今日、本周、本月、永久”）；`ShopOffer.destination = 22`（`PurchaseDestination`：BAG 1、PENDING_CLAIM 2，购买确认页提示物品去向；实际落点以结果 `grants` 与视图为准）；币种：`currency_id` 是字符串，协议可表达多币种，P2 只有灵石，**客户端遇到不认识的币种 ID 时商品照列、价格处显示“暂不支持”，不丢弃**（`loc` 文案键“暂不支持”由前端定）。**④待处理标记清除（ISS-244）**：终态结果 = `SUCCESS`、`REJECTED`、`FAILED_RETRYABLE`、`FAILED_FINAL`；每条终态 `AssetCommandResult.views` 必带，`views.pending_cleared` 必含本结果 request_id（没有其他视图变化的 REJECTED、FAILED_FINAL 也给只含它的 views）；`UNKNOWN` 不清除，查询到终态才清；经 `AssetResultQueryReply.result` 重放的原结果同样带。**需要前端做的**：①删掉“命令有结果就自行清待处理标记”的兜底，只按 `pending_cleared` 清；②仓库“不可存入”按 `store_blocks` 显示并去掉角色绑定推断；③角色窗口接 114/207 与属性明细；④商店回购页、限购周期、购买去向、未知币种显示；⑤可选：新枚举（`StoreBlockReason`、`AttributeSourceGroup`、`LimitPeriod`、`PurchaseDestination`）进 `enums.ts` 时重跑 `gen-proto-enums.ts`（`asset_views.proto` 已在 SOURCES 则自动带出，`world_combat.proto` 需确认）。无新错误码，无需新文案键，`errors.test.ts` 不受影响 | 待处理 |
| 2026-12-02 | 合同任务（技能详情显示数据，试玩反馈“技能提示太简单”） | **字段一览**（只增；不加错误码；服务端算好，客户端不算公式）。`SkillDisplay`（装在 `SelfState.skills = 27` 与 `SelfSkillsChanged.skills`）新增：`description_key = 15`（描述文案键，空＝无描述）、`damage_type = 16`（string，配置 `damage_type` 原值，同 `DamageDealt.damage_type`，空＝不造成伤害）、`windup_ms = 17`（前摇＝施放时间，0＝瞬发）、`effect_summary_key = 18`（附加效果摘要文案键，空＝无）、`damage_min = 19`、`damage_max = 20`（预计伤害范围当前值，单次命中、未计目标防御，两者为 0＝该技能不造成直接伤害，不显示伤害行）。已有可用于提示的字段：`name_key`、`icon_id`、`resource_id` 与 `cost`（法力消耗）、`cooldown_ms`、`range_mm`（0＝以自己为中心或未知）。**属性变化时更新**：下行 `WorldEvent.skill_damage_sync = 28`（`SkillDamageSync{ranges 1: SkillDamageRange{skill_id 1, damage_min 2, damage_max 3}[], panel_version 2}`），随同一 tick 的 `AttributesSync` 之后发送，只列范围变化的技能；按 `skill_id` 整体替换技能的 `damage_min/max`，`panel_version` 旧于已有版本的丢弃。**需要前端做的**：①技能提示读以上字段显示；描述与效果摘要文案键要进文案表（键值由 F 线或 D 线录技能配置时提供，空串不显示该行）；②处理 `skill_damage_sync` 事件；③服务端计算与下发在 A 线（见 `P2/A.md` 他方请求），落地前字段为 0，提示按“不显示伤害行”处理即可 | 待处理 |
| 2026-12-02 | B 线（P2-B03） | 资产命令执行器已合入，前端可按下列服务端行为接线（不改协议）：①网关起接收 `AssetCommand`、`PickupRequest`、`AssetResultQuery`、`AssetViewRequest`，不再因“上行负载不接受”断开连接；地图循环处理它们归 P2-B04，在那之前命令送达后不会有回复，按 `net.request_timeout_ms` 超时后走查询路径即可（查询同样要等 B04 才有回复）。②限流：`AssetCommand` 计入 `INVENTORY` 桶、`PickupRequest` 计入 `PICKUP` 桶（各 10 次/秒、突发 20，超限回 `ErrorReply` RATE_LIMITED 带 request_id）；同一 request_id 的重复不计超限；查询与视图请求不计这两个桶。③待处理标记：除 `UNKNOWN` 外四种结果（SUCCESS、REJECTED、FAILED_FINAL、FAILED_RETRYABLE）的 `AssetCommandResult.views.pending_cleared` 都带本 request_id，不带别的视图的被拒结果也带，查询重放的原结果同样带（ISS-244、ISS-247，与 P2-S07c 协议注释一致），收到即可删标记，兜底可以去掉；`UNKNOWN` 不清，只查询。④查询：`FOUND` 的 `result` 与第一次下发的逐字节相同；`IN_PROGRESS` 稍后再查；`NOT_FOUND`（带 `ASSET_REQUEST_UNKNOWN`）才可用同一 request_id 重发；断线期间不排队（DEC-2026-162）。⑤同一 request_id 换了内容回 REJECTED + `REQUEST_ID_REUSED` | 待处理 |
| 2026-12-02 | D/F 线（技能详情文案键，剑修 8 个） | **技能提示的描述与附加效果摘要文案键**（配置 `data/config/skill/skills.yaml`；请前端写进 `zh-CN.ts`，短句即可，不写死数值，数值看提示里服务端下发的字段）。**描述**沿用技能配置已有的 `desc_key`（服务端填进 `SkillDisplay.description_key`），这 8 个键 `zh-CN.ts` 里已有中文，可按下面要点复核：`loc.skill.qmj_a0.desc`（近身单体普攻）、`loc.skill.qmj_a1.desc`（向前扇形斩击，冷却短，可侧移躲开）、`loc.skill.qmj_a2.desc`（向前突进攻击路径上的敌人，带护盾与短暂霸体；不能穿墙，落空失去进场机会）、`loc.skill.qmj_a3.desc`（大范围扇形横扫，打多个目标更划算）、`loc.skill.qmj_s1.desc`（蓄力重击单体，有明显预警、可被打断）、`loc.skill.qmj_s2.desc`（突进到带破绽的目标身边斩击）、`loc.skill.qmj_q1.desc`（消耗剑气，伤害身边一圈敌人）、`loc.skill.qmj_q2.desc`（在指定位置布剑阵，持续伤害阵中敌人，前摇长）。**附加效果摘要**是新列 `effect_summary_key`（服务端填进 `SkillDisplay.effect_summary_key`，空串不显示该行；其余门派暂未录，为空），8 个新键与建议要点：`loc.skill.qmj_a0.effect`（无附加效果；出手间隔随攻速缩短）、`loc.skill.qmj_a1.effect`（范围伤害，不带控制）、`loc.skill.qmj_a2.effect`（突进后获得护盾与短暂霸体；对玩家时护盾减半）、`loc.skill.qmj_a3.effect`（有目标上限；只命中一个目标时伤害降低）、`loc.skill.qmj_s1.effect`（目标有破绽时消耗破绽，伤害提高）、`loc.skill.qmj_s2.effect`（只能对带破绽的目标施放；不能连续刷新）、`loc.skill.qmj_q1.effect`（没有剑气时伤害降低；只命中一个目标时伤害降低）、`loc.skill.qmj_q2.effect`（剑阵持续数秒，每秒造成伤害；持续伤害不暴击、不吸血，离开阵范围即可躲开） | 待处理 |
| 2026-12-08 | D 线（P2-D03 物品模板） | **堆叠物品名称文案键**（`data/config/item/item_templates.yaml`；视图 `StackView.name_key` 取行的 `display_name_key`，约定 `loc.item.<template_id>.name`；请进 `zh-CN` 文案表，未登记前背包显示模板 ID）。键与建议中文：`loc.item.mat_ref_lq.name` 青石砂、`loc.item.mat_ref_zj.name` 玄水铁、`loc.item.item_hp_potion_t1.name`…`_t5.name` 归血散（阶用界面角标，名称可统一“归血散”，也可带阶名“归血散·一阶”，由前端定）、`loc.item.item_mp_potion_t1.name`…`_t5.name` 回灵散（同上）、`loc.item.item_return_talisman.name` 归营符、`loc.item.item_help_flare.name` 求援烟标、`loc.item.item_xinglu_jade.name` 行路玉牌（任务物，来自 MQ101）。另有两个效果名键 `loc.effect.potion_hp_regen.name`、`loc.effect.potion_mp_regen.name`（归血散、回灵散的恢复效果，非必显示）。**物品描述**：表里没有 `desc_key` 字段（设计没给物品描述文案），提示里要显示描述请向总指挥提需求，由 D 线加字段与键。品质：堆叠物品设计没有品阶，`StackView.quality_id` 为空，不要显示品阶边框 | 已完成（2026-12-08 前端：15 个名称进 zh-CN.ts，分阶药品按总指挥写“一阶归血散”；item-names.test 核对配置里每个键都有文案；阶数角标需要视图带阶数，另提） |
| 2026-12-08 | B 线（P2-B05） | **StackView 两个新字段**（协议增量）：`realm_tier = 15`（int32，item_templates.realm_tier 1–5，不分阶为 0，背包阶数角标用）；`locked = 16`（bool，堆叠的锁定状态，与 `ItemInstanceView.locked` 同义；锁定的堆叠不能丢弃、不能进账号仓库，拆出的新堆叠保持锁定，与锁定状态不同的堆叠合并回 `BAG_STACK_MISMATCH`，锁定的消耗品仍可使用）。**另请**：两个字段让 `scripts/measure-layers.test.ts` 的网络层体积变成 61452 字节，超过测试里写死的 60×1024=61440（超 12 字节），B 线不能改 web/，请前端调预算或压网络层 | 已完成（7a1c4737） |
| 2026-12-08 | B 线（P2-B05） | **新错误码 `ERROR_CODE_BAG_ITEM_NOT_DISCARDABLE = 2126`**：丢弃任务物品或模板不允许丢弃（`droppable = false`）的物品时返回（ISS-264；任务物不再借用 `BAG_ITEM_NOT_USABLE`）。请加文案“该物品不能丢弃”。另：ITEM_USE 对配置标 `use_closed` 的消耗品（归营符、求援烟标、归血散与回灵散各阶）在 P2-A16 前回 `BAG_ITEM_NOT_USABLE`，不扣物品 | 待前端 |
| 2026-12-16 | 后端（w01 布局 v3，总指挥裁定） | **w01 新增三名无服务任务 NPC**：阿绫 `npc_qh_04`、鹿青崖 `npc_wl_02`、闻溪照 `npc_qm_02`，`service_ids` 为空，只有名字与一句闲聊（`loc.npc.<名>.greet`，已在 `zh-CN-npc.ts`）。现在客户端只在 NPC 服务菜单里显示 greet，没有服务的 NPC 点开后请只显示问候（或头顶气泡），不显示空菜单 | 已做（2026-12-16 前端）：没有服务的 NPC 点开只显示问候，不出空菜单；“没有可办理的事项”文案删除 |
| 2026-12-16 | 后端（w01 布局 v3，总指挥裁定） | **叙事点摆件绘制**：w01 地图标记新增类型 `NARRATIVE`（还有 `VIEWPOINT`、`EVENT`，暂不显示），叙事点 `np_qh_1` (104,44)、`np_qh_2` (150,96) 带 `art_id` ENV_NPQH1_DEFAULT_LANDMARK_V001、ENV_NPQH2_DEFAULT_LANDMARK_V002。请在 `render-config.json` 加这两件的 fit，并让烘焙标记里的 `NARRATIVE` 按地标同样的方式画进排序层。标记现为 `enabled:false`，启用由后端随叙事玩法打开；地图标记另有新字段 `facing_deg`（0 为东、逆时针），NPC 朝向由服务端出生朝向下发 | 已做（2026-12-16 前端）：两件 fit 加进 `render-config.json`（脚底锚点取美术交付说明 (768,889)、(768,898)）；`NARRATIVE` 只在 `enabled` 为真时画，VIEWPOINT、EVENT 不画；NPC 进视野时按快照朝向站（`scene/facing.ts`） |
| 2026-12-17 | 管线 D（P2-D16，总指挥裁定） | **地标摆放规格改从资源清单读**（23aa4de8）：`manifest.json` 里有定稿图的地标条目新增可选字段 `fit: { srcSizePx, anchorPx, srcPxPerM, shadowRadiiM, shadowAlpha? }`，含义与 `render-config.json` 的 `landmarkArt.byResource` 相同（`shadowAlpha` 缺省时用全局 `landmarkArt.shadowAlpha`）；数据来自 `data/assets/landmark_fits.yaml`，现覆盖全部 116 张地标图（w01、W02、TOWN-01 的全部摆件都在内）。请 `web/src/assets/manifest.ts` 解析 `fit`（可选，旧清单没有），`scene/landmark-art.ts` 的 `planLandmarks` 先用清单条目的 `fit`，没有再退回 `render-config.json`；皮肤条目不带 `fit`，沿用基础条目的。格式见 `docs/architecture/assets.md` §9 | 已完成（5022f014） |
| 2026-12-17 | 地图 D（DEC-173，总指挥裁定） | **w01 摆件改用烘焙产物的 `props` 数组画**（b6a77ec8，哈希 df4e8100）：地图烘焙 JSON 顶层新增可选键 `props`（地图有摆件时才有），平铺数组 `[{id, art_id, x_mm, y_mm, mirror}]`，已全部展开（成串摆件每件一条，id 为 `<源id>#<序号>`），按源 id 字节序再按序号排序。`x_mm`/`y_mm` 是脚底锚点（整毫米），`mirror: true` 表示图片水平镜像（偏南北走向的栅栏段）。摆件不阻挡、不可选中、没有玩法含义；规格按 `art_id` 取资源清单条目的 `fit`。请把 `props` 和带图的 LANDMARK 标记画进同一个排序层（含遮挡淡化）。w01 现有 444 件；W02、TOWN-01 的旧 `deco_*` 标记不变。源格式见 `data/maps/README.md` §2.6 | 已完成（0a5b91c3） |
| 2026-12-17 | 地图 D（P2-D17 山海城完整布置，总指挥审定） | **①按地图选地表图集**：地表铺贴的图集按 `world/maps.yaml` 该地图行的 `art_bundle_id` 选（town01 是 `ENV_TOWN01_CITY_ATLAS_V001`，w01 `ENV_QINGQIU_OUTER_ATLAS_V001`，w02 `ENV_W02_MARSH_ATLAS_V001`），不写死。**②山海城铺地材质→格子表**：地图 Schema 的地表材质新增 `street`（街面）、`plaza`（广场）、`courtyard`（坊院）、`verge`（路肩）四个城市材质（只供客户端）。`ENV_TOWN01_CITY_ATLAS_V001` 是 5×2 格，每格 512 像素、对应 4 米，用第 0–3 列（第 4 列空）。第 0 行纯材质：street [0,0]、plaza [1,0]、courtyard [2,0]、verge [3,0]。第 1 行过渡块（“A>B”表示 A 在上层）：street>plaza [0,1]、street>verge [1,1]、courtyard>verge [2,1]、plaza>courtyard [3,1]；street>courtyard 暂借 plaza>courtyard 一格（美术缺这一格，已在 E 线登记）。town01 的地表：默认 verge，坊院阻挡与功能点门前是 courtyard，中央八边形 plaza，六条街 street（按列表顺序后写的盖上面；西南、东南、东、北四条街的铺地止于城门洞内，整条街面不出城墙轮廓，路线 routes 仍到城门圈中心）。**③town01 摆件同 w01**：全部在烘焙产物顶层 `props`（211 件：城门 3、屋舍 32、街灯 14、摊位 3、树与盆栽 10、巷口门 2、城墙转角/端墩 14、城墙直段 133，南北走向的直段 `mirror: true`）；原 `deco_sh_*` 标记已删除。昆仑主门仍是 `lm_sh_kunlun_gate` 地标。新哈希见 stage_scope | 已完成：①按 map_id 选图集（`render-config` `ground.atlasByMap`，town01 结果与 `art_bundle_id` 一致，w01 用默认图集也一致；art_bundle_id 不在烘焙与协议里，后端确认按 map_id 选即可）4bcb73bd；w02 沼泽图集未接（w02 数据用 grass/dirt/stone/shallow_water，与沼泽格 dry/mud/bank/shallow 不是一一对应，另议）。②四种城市材质与格子表 4bcb73bd，street>courtyard 暂借 plaza>courtyard 本次补上；主街、广场 8 米、坊院 6 米一格 321bdb7b。③摆件已按顶层 props 画（同 w01），城墙、补墙阻挡不画台 edb011a6 |
| 2026-12-17 | 地图 D（P2-D18 摆件实体阻挡，总指挥裁定） | **烘焙产物的 `blockers` 里多了两类不该画成岩台的阻挡，请世界画面跳过**：①ID 以 `prop:` 开头的（实体摆件：w01 营地木栅、帐篷、驿棚、补给、火塘 41 块；town01 屋舍、摊位、巷口门与十处功能建筑 47 块，占地见 `data/maps/prop_footprints.yaml`），画面已由 `props` 与地标图表现；②ID 以 `pfill_` 开头的（摆件补缝，藏在帐篷背后或屋舍之间：w01 `pfill_qh_*` 7 块、town01 `pfill_sh_*` 4 块）。现在 `scene/whitebox.ts` 的 `drawBlockers` 把 `whiteboxFromBake` 给的全部阻挡画成岩台/矮石台，合入后营地会出现帐篷下的岩台、木栅变成细长崖。**只改画法**：移动预测（`predict/bake-map.ts` 的边表判定）、寻路（`nav-source.ts`）照常读全部阻挡，不用改；小地图是否画这两类由前端定（画上能看出哪里走不过去）。规则见 `data/maps/README.md` §2.7“画法”。w01、town01 navmesh_version 2→3，新哈希见 stage_scope（待用户批准）；画面改好之前这次地图不要部署 | 已完成（edb011a6 起 `prop:` 不画台崖，54ac115c 加 `pfill_`，规则在 `scene/blocker-style.ts` 的 UNDRAWN_PREFIXES，任何地图都生效；w02 新增的木棚、摊棚、火盆、玄蛇碑等 `prop:*` 同样跳过，小地图照画） |
| 2026-12-18 | 地图 D（w02 正式摆位 v1.1，总指挥审过） | **w02 的深水与芦荡阻挡不要画成岩台**。`blk_bs_2`（北岸深水）、`blk_bs_4`（东岸深水）是深水，`blk_bs_1`（西岸芦荡）是芦苇荡，现在 `drawBlockers` 一律画成岩台/矮石台。请按水面与芦荡表现：深水两块的地表已铺 `deep`（阻挡外扩 2 米），画面上只留深水、不起台子；芦荡外围已铺 `shallow_water`（外扩 3 米），沿东缘摆了成排芦荡带 `bs_reedbank`（`ENV_W02BANK_MARSHREEDSTRAIGHT_LANDMARK_V001`，端件 `bs_reedbank_end_s`），阻挡本身画成浅水加芦苇即可。南岸断堤 `blk_bs_3` 地表是 `bank`，北沿有成排断堤件 `bs_levee`，照旧画土堤。另：w02 新增 `prop:bs_shed_*`、`prop:bs_stall_yao`、`prop:bs_brazier_*`、`prop:lm_bs_xuanshebei` 实体摆件阻挡，按 2026-12-17 P2-D18 那条跳过不画。移动预测与寻路照常读全部阻挡。w02 navmesh_version 1→2，新哈希见 stage_scope（待用户批准） | 待前端（前端 2026-12-18 已做：b9f4bac2 起 w02 深水、芦荡阻挡不画台崖）|

进度（2026-12-02，画面比例基准，用户定照 mir3 原型）：世界改固定像素（角色约 66 像素，1920×1080 视野约 44×49 米），比 1920×1080 大的窗口以它的视野为上限框、框外遮罩且不画实体；HUD 与窗口式面板改固定 CSS 像素（自身框 280×78、目标框 340、小地图 140、聊天 360×160、技能格 46 间距 3、系统按钮 44×36、最小可点 28），尺寸与实测见 `docs/architecture/world-projection.md` 第 6 节。

待办（2026-12-02 收工时记，明天由总指挥安排）：
- **DRIFT 4.4 米复现**：全量 e2e（对 78a5021a）里 p1/2-solo 第 6 步“WASD 来回走 20 秒”出现一次纠正 `{"tick":1838,"reason":"DRIFT","errorM":4.446,"action":"snap"}`。“施法当移动锁”已修并部署（ee005784），这次是新的。下一步：部署后单独重跑这一条，导出纠正记录与同时段事件序列（moveLockSync、castStarted、受击、位置纠正），交后端对照 tick 1838 附近服务端的位置推进。
- **重跑**：p1/3-duo 第 13 步“甲乙合打同一只怪”（页面中途被关，疑似连带）与 tests/training.spec.ts 练功点截图（4 分钟超时），部署 993943b2 后重跑看原因。
- **已修待验**：登录标志区预留（26bd84ba）修了 1280×720 面板出底与 4 条登录布局用例，部署后全量 e2e 确认；account-shots 对本地开发服务会卡在启动检查，只对开发机跑。
- **小尾巴**：样张页五态规则放宽后（FRONTEND_BACKEND §3），Gallery.test 仍要求每个样张 ≥5 态，下次动样张时改；2520×1080 遮挡测量并进大屏遮罩测试；版本号被切在开发预览没复现，开发机上看一眼。
