# P0 · D 线：工具、配置与运营台

本阶段目标：搭好全仓库的工程地基，把 26 个配置域的 Schema、加载器、校验器和 P0 公式要用的正式数据做出来，再用 `shj-sim` 和“数值工作台”把 A、B 两线的公式库变成能跑、能看、能核对的结果。

本线目录：`data/**`、`server/internal/{gamedata,gmapi}/**`、`server/cmd/**`、`ops/**`、`tools/**`、`deploy/**`、`Makefile`、`proto/shj/v1/{gm,config}*.proto`。

通用要求：

- Go 代码先写失败的测试再写实现；`tools/` 与 `ops/` 的 TypeScript 逻辑先写 vitest。
- 本线不写任何公式。`shj-sim`、工作台接口、校验器需要计算时一律调用 `server/internal/rules`；发现缺函数，在 A 线或 B 线文件的“他方请求”里登记。
- `tools/equipment_growth_validator.py` 由另一个会话维护，本线只调用，不修改。
- 参考项目 mir3 的工程骨架可以移植（各任务里写明目录）；移植时去掉写死的主机地址、端口和口令路径，改读环境变量。
- 报告默认输出到 `reports/`（生成物，不进 git）。每份报告的头部写明规则版本、配置哈希、种子、命令行和生成时间（`02_requirements/05`§14）。

## 任务

- [x] **P0-D01 仓库脚手架、`make check` 与协议生成**（M；依赖 P0-S01、P0-S02、P0-S06）
  - 依据：`AGENTS.md`§5、§6、§9、§11；`docs/tasks/README.md`§5、§6；NFR-MAINT-002、NFR-MAINT-004、NFR-MAINT-005、NFR-SEC-005
  - 测试先行：
    - [x] 覆盖率门槛脚本：给它一份 `rules` 包覆盖率为 79% 的报告，退出码非零；80% 时为零
    - [x] 导入方向检查：夹具里让 `rules` 导入 `gamedata`，检查失败并指出文件
    - [x] 禁用调用检查：夹具里在 `rules` 下调用 `time.Now` 或导入 `math/rand`，检查失败
    - [x] 基准回退检查：给两份基准结果，慢 25% 的那项被报出，慢 10% 的不报
    - [x] 放入一个未格式化的 Go 文件和一个有类型错误的 TypeScript 文件，`make check` 分别失败
  - 实现：
    - [x] `Makefile` 目标：`check`、`test`、`test-offline`、`gen`、`data-check`、`design-link`、`design-check`、`assets`、`assets-report`、`sim-*`、`deploy`、`e2e`；每个目标带一行说明
    - [x] `make check` 依次执行：格式、`go vet`、`staticcheck`、Go 单元测试带 `-race`、覆盖率门槛（`rules`、`asset`、`domain` 三类包）、导入方向、禁用调用、TypeScript 类型检查与 vitest、包体积预算（脚本由 P0-C02 提供，提供前这一步跳过并打印提示）、基准回退
    - [x] `make gen`：`buf lint` 后生成 Go 代码到 `server/internal/gen`，生成 TypeScript 代码到 `web/src/gen` 与 `ops/src/gen`；只用本地插件。参考 mir3 的 `buf.yaml`、`buf.gen.yaml`
    - [x] `.env.example`：列出 P0-S01、P0-S07 定下的全部变量名，值留空
    - [x] 构建产物带版本信息（提交哈希、构建时间、配置哈希）
  - 完成标准：干净检出后 `make gen && make check` 通过；`make help` 列出全部目标

- [x] **P0-D02 持续集成、设计文档保护与开发机部署骨架**（M；依赖 P0-D01）
  - 依据：`AGENTS.md`§1、§9、§10、§11；`05_technology/01`§1；NFR-SEC-004、NFR-SEC-005、NFR-MAINT-005
  - 测试先行：
    - [x] 在临时仓库里强行加入一个位于设计文档目录下的文件：提交前检查拒绝，持续集成里的同一检查也拒绝
    - [x] 文件里出现形似内网地址、口令或令牌的内容时，密钥扫描拒绝；`.env.example` 的空值不误报
    - [x] 在一个 git worktree 里执行 `make design-link`：设计文档目录可读；重复执行不报错；链接本身不出现在 `git status`
    - [x] 没有设置 `SHJ_DESIGN_DIR` 时，`make design-link` 给出明确提示并以非零码退出
    - [x] 部署脚本的演练模式打印出的全部端口都在 18000–18999 之间，且与 `deploy/PORTS.md` 一致
  - 实现：
    - [x] 持续集成：每次推送执行 `make gen` 后检查无差异、`make test-offline`、其余 `make check` 步骤、设计文档保护检查、密钥扫描；运行环境为 amd64
    - [x] 提交前检查的安装脚本（`make hooks`）
    - [x] `make design-link`：在当前工作目录建立指向 `SHJ_DESIGN_DIR` 下各设计目录的链接
    - [x] `deploy/compose.yaml`：PostgreSQL、Redis、静态站点，外加给工作台接口留的服务位；`deploy/deploy.sh` 读 `SHJ_DEV_HOST`，在开发机上生成口令并只保存在不进仓库的文件里。参考 mir3 的 `deploy/`
    - [x] `make deploy`、`make status`、`make logs`、`make down`
  - 完成标准：持续集成对 `main` 全绿；开发机上 PostgreSQL 与 Redis 可用，P0-B16 的集成测试能连上；仓库里搜不到任何内网地址

- [x] **P0-D03 素材转换工具移植与占位图生成器**（M；依赖 P0-D01）
  - 交付：`tools/assetpack`、`tools/placeholder`、`ASSET_LICENSES.csv` 的表头与 Flare 那几行
  - 依据：`docs/tasks/README.md`§8；`AGENTS.md`§8；`03_content/13`§2、§13、§15 的 ART-AT-010、ART-AT-012
  - 测试先行（vitest）：
    - [x] 资源清单的每个条目有资源 ID、类型、文件、尺寸、`placeholder` 标记和许可引用；缺任何一项时构建失败
    - [x] 占位图：同一资源 ID 两次生成的图片逐字节相同；尺寸符合类别规定；同一类别底色相同；图上有可读的资源 ID 文字
    - [x] 清单引用的文件全部存在；`ASSET_LICENSES.csv` 里找不到来源的素材使构建失败（ART-AT-012）
    - [x] 转换产物写到不被 git 跟踪的目录
    - [x] `make assets-report` 的占位计数与清单一致
  - 实现：
    - [x] 从 mir3 的 `tools/assetpack` 移植 Flare 素材转换（角色、怪物、地表、特效、音效）；上游素材目录由环境变量指定，只使用 Flare
    - [x] 占位图生成器：读取资源登记清单里的图标资源 ID（技能、装备、兽魂、物品），生成纯色底加文字的图。正式数据录入前用夹具清单，录入后（P0-D08～P0-D10）改读 `data/config` 并重新生成
    - [x] 资源清单的生成与校验；`art/<类别>/<资源ID>.png` 存在时自动替换占位并把 `placeholder` 置为否
    - [x] `make assets`、`make assets-report`
  - 完成标准：`make assets` 后 P0-C06 能按 ID 取到全部已登记资源；`make assets-report` 列出当前全部为占位的资源

- [x] **P0-D04 配置约定与 P0 所用十三个域的 Schema**（M；依赖 P0-S05）
  - 依据：`06_data/04`§2、§3、§4、§5、§6、§7、§8.1、§8.3、§10（PK 与兽魂维修、自动战斗部分）、§10.1（税与估值部分）；`02_requirements/23`§11.1；NFR-MAINT-001、NFR-MAINT-002
  - 范围：境界成长、门派基础、技能与状态、战斗全局（含构筑表）、物品装备、资质词条、套装唯一、装备生产、兽魂、怪物、掉落、PK 死亡、经济市场
  - 测试先行：
    - [x] 每张表一份合法样例通过校验
    - [x] 每张表的每个必填字段各有一份“缺这个字段”的样例，全部被拒绝（样例由脚本从合法样例生成）
    - [x] 后缀类型：`_bps` 超出范围、`_ms` 为负、`_m` 不是最小网格的倍数、`_weight` 不是整数时被拒绝
    - [x] 同一含义同时出现秒字段和毫秒字段时被拒绝
    - [x] 公式字段没有声明取整方式时被拒绝
    - [x] 公共元数据缺失或 `status` 取值非法时被拒绝；`id` 重复被拒绝
    - [x] 只允许参数引用的表（自动战斗规则、兽魂维修规则）里直接写数字时被拒绝
  - 实现：
    - [x] 机器 Schema 文件放 `data/schema/<域>/`，公共片段（元数据、后缀类型、取整枚举、坐标对象）单独成文件
    - [x] 字段名照 `06_data/04` 的清单，不新增；实例类字段（装备实例、兽魂实例）不进配置 Schema
    - [x] 每张表一份示例文件放 `data/schema/<域>/examples/`
  - 完成标准：测试通过；十三个域在 `06_data/04`§5–§8、§10、§10.1 列出的表都有 Schema

- [x] **P0-D05 配置加载器 `gamedata`：全量校验后原子替换**（M；依赖 P0-D04）
  - 依据：`06_data/04`§1、§13、§14；`05_technology/01`§6；NFR-REL-005、NFR-OBS-001、NFR-MAINT-001
  - 测试先行：
    - [x] 全部表合法：加载得到一份快照，快照带版本、哈希、生效时间；同样的文件两次加载哈希相同，改一个字节哈希不同
    - [x] 任意一张表不合法：整次加载失败，当前快照不变，错误信息指出文件、对象 ID 和字段
    - [x] 重载时读者不会看到“一半新一半旧”：并发读取与重载同时进行一千轮，每次读到的各表哈希都属于同一份快照（带 `-race`）
    - [x] 配置目录不可读时保持最后一份好的快照，不变成空表或零值
    - [x] 回滚到上一份快照后哈希与原来相同
    - [x] 快照是只读的：尝试修改返回的切片或映射不会影响快照内部
    - [x] 模糊测试：随机损坏的 YAML 不会让加载器崩溃
  - 实现：
    - [x] `Load(dir) (*Snapshot, error)`：解析、Schema 校验、交给校验器注册表（P0-D06 接入）、构建只读快照
    - [x] `Store`：持有当前快照的原子指针，`Swap`、`Rollback`、`Current`
    - [x] 状态变化写结构化日志，字段照 `config.release.changed`（`06_data/03`§11）；事件发送留给有埋点管道的阶段
    - [x] 只依赖 YAML 解析库与 Schema 校验库，新增依赖在提交说明里写理由
  - 完成标准：测试通过；`BenchmarkLoadAll` 在正式数据上不超过 2 秒

- [x] **P0-D06 校验器框架、`shj-cfg` 与第一批配置校验**（M；依赖 P0-D05、P0-A06、P0-A08、P0-A11、P0-B06、P0-B15）
  - 依据：`06_data/04`§16、§17；`02_requirements/21`§9；`02_requirements/22`§9；`02_requirements/05`§8.1、§10.1；NFR-MAINT-002、NFR-REL-005
  - 范围：CFG-CHK-001、CFG-CHK-002、CFG-CHK-003、CFG-CHK-004、CFG-CHK-005、CFG-CHK-006、CFG-CHK-007、CFG-CHK-013、CFG-CHK-016、CFG-CHK-020、CFG-CHK-021、CFG-CHK-023、CFG-CHK-024
  - 测试先行（每项一组通过夹具、至少一组失败夹具，失败信息含校验编号）：
    - [x] CFG-CHK-001：ID 重复、引用不存在、引用类型不匹配各一个反例（任务循环的检查随任务域在 P0-D07）
    - [x] CFG-CHK-002：少一个技能、多一个节点、功法数不是每门派两条
    - [x] CFG-CHK-003：模板不是 55 个、某境界缺一种门派武器、整套基础预算不等于规定值、套装阈值不可达、唯一装备过滤后没有合法来源
    - [x] CFG-CHK-004：少一个物种、合成结果能到仙品、绑定魂进入顶级池
    - [x] CFG-CHK-005：区域怪不是 40 个或团队首领不是 3 个、掉落配置引用不存在。行为与地图引用两项在 P0 登记为“未启用”，等对应数据录入的阶段打开
    - [x] CFG-CHK-006：过滤后权重合计为 0、权重不是整数、掉落次数为负
    - [x] CFG-CHK-007：调用 `econ/arb`，人为加入一条正收益配方后被拒绝（商店、回购、税费的边由后续阶段补）——测试注入 `forgetest` 参数；正式配置要等 `gamedata/bind`（P0-D11）提供 `forge.Params`，之前注册表显示“未启用：等 gamedata/bind”
    - [x] CFG-CHK-013：快照缺哈希、变更单号或校验单号
    - [x] CFG-CHK-016：自动战斗规则或兽魂维修规则里另写了数值
    - [x] CFG-CHK-020：品阶池缺一种来源类型或同一来源两行；词条数量、档位、家族权重表缺某个品阶或部位
    - [x] CFG-CHK-021：继承方向不是“同级或向上”、打造产物节点不是“取最低”、教学装分解产出不为 0
    - [x] CFG-CHK-023：离线静修、追赶、月契修行加成没有各用独立账户
    - [x] CFG-CHK-024：系统最低估值表缺某个品阶；表外资产的直接交易动作不是拒绝
    - [x] 另加三项不在编号表里但设计要求在发布时拒绝的检查：触发链能回到自身（调用 P0-A06）；任一属性或单次结算可能超过安全阈值（CBT-B08）；技能预算越界且未登记例外（调用 P0-A08）——前两项已做（`CFG-X-TRIGGER-CYCLE`、`CFG-X-SAFETY`）；技能预算项已启用（`CFG-X-SKILL-BUDGET`，P0-D11 绑定 SKILL-SKILLS-V1 的区间与例外，技能行缺治疗护盾占比、控制时长等输入的记为告警跳过，ISS-105）
  - 实现：
    - [x] 校验器注册表：编号、失败等级、适用的配置域、状态（生效、该域尚无数据、未启用及原因）
    - [x] `shj-cfg check`：输出人读报告和机器可读结果，阻塞级失败时退出码非零；`shj-cfg hash`；`shj-cfg doc`（把配置快照生成成参考表，供与设计文档对照）
    - [x] `make data-check` 调用 `shj-cfg check`；加载器在快照生效前调用同一注册表
    - [x] 来源可达与套利、定价类检查直接调用 A、B 线函数，不重写——触发链调用 P0-A06；套利（P0-B15 `arb`）与定价（P0-B06 `item.CheckEffectPricing`）与来源可达枚举（P0-A11 `loot.EnumerateSources`）都经 `gamedata/checkbind` 接上 `gamedata/bind`（P0-D11）；套利等 NPC 回收价参数、来源可达等 LUCK-EQUIP-V1、效果定价等定价分量字段录入后才判得出结果（见他方请求）
  - 完成标准：测试通过；`shj-cfg check` 对示例数据输出 26 行，每行有编号、状态和说明

- [x] **P0-D07 其余十三个域的 Schema 与第二批配置校验（夹具驱动）**（M；依赖 P0-D06、P0-B13）
  - 依据：`06_data/04`§2、§8.2、§9、§10、§10.1、§11、§12、§16；NFR-MAINT-002
  - 范围：世界地图、任务内容、NPC 服务、社会系统、活动、商业、账号基础、成就收藏、举报处罚与反作弊、客户端体验、运营控制、跨服赛事与迁移、合规规则。校验项：CFG-CHK-008、CFG-CHK-009、CFG-CHK-010、CFG-CHK-011、CFG-CHK-012、CFG-CHK-015、CFG-CHK-017、CFG-CHK-018、CFG-CHK-019、CFG-CHK-022、CFG-CHK-025、CFG-CHK-026
  - 测试先行（每项一组通过夹具、至少一组失败夹具）：
    - [x] CFG-CHK-001 的任务循环部分与 CFG-CHK-008：任务前置成环、主线数量不对、同一奖励包被两条任务引用
    - [x] CFG-CHK-009：入口、复活点、撤离点落在地图边界外或与危险区重叠
    - [x] CFG-CHK-010：商品引用不存在、限购周期缺失
    - [x] CFG-CHK-011：本地化键或资源 ID 不存在；缺的是预警或风险文本时为阻塞级，缺的是装饰资源时为告警
    - [ ] CFG-CHK-012：商品缺地区、未成年人规则、退款规则或批准版本——地区、价格、退款已做；未成年人规则与批准版本 `sku` 没有字段名（ISS-110），未做
    - [x] CFG-CHK-018：公共赐福或付费商品带灵石、材料、掉率或战斗字段；付费修为出现月契乘区与月契离线日上限以外的来源
    - [ ] CFG-CHK-015：奖励包缺预算账户或任务子账；任一分量超上限（调用 P0-B13）；渡劫引物包的向量不全为 0——缺预算账户、子账、预计资格与领取率、引物包向量非 0 已做；“任一分量超上限”要调用 `econ.CheckBundle`，等 `gamedata/bind` 绑定 `econ.Params`，未做
    - [x] CFG-CHK-017：按类型必填的字段缺失；状态机引用解析不到
    - [x] CFG-CHK-019：速度窗口少于两档、自动处罚被打开
    - [x] CFG-CHK-022：免费容量与付费扩展重叠、挂单上限超过最大值、成就授予容量
    - [x] CFG-CHK-025：刷新池没有预算 ID、预算随人数缩放、实例规则缺时限或到时处理
    - [x] CFG-CHK-026：处罚时限超上限、标准补偿可以手填金额或含修为与灵石以外的分量
  - 实现：
    - [x] 十三个域的机器 Schema，字段只写到 `06_data/04` 已列出的为止；跨服域按 `06_data/04`§2 的说明只建占位，不补字段
    - [x] 十二个校验器注册进 P0-D06 的注册表；对应域没有正式数据时状态显示“该域尚无数据”
    - [x] CFG-CHK-014 需要读运行库里的历史实例，只登记为“未启用：需要运行库”，由有资产数据的阶段实现
    - [x] 每个域写一段“正式数据由哪个阶段录入”的说明，放 `data/config/<域>/README.md`
  - 完成标准：测试通过；`shj-cfg check` 的 26 行里没有“未登记”的编号

- [x] **P0-D08 正式数据录入一：境界、门派、技能与状态、战斗规则**（M；依赖 P0-D05）
  - 依据：`02_requirements/06`§3、§4.1、§6、§7、§7.1、§9、§10；`02_requirements/04`§2.2、§5–§8、§9.2、§11；`02_requirements/05`§2、§6.4、§7.0.1、§9、§10；`06_data/04`§5；主数值表§2、§3.3；NFR-MAINT-001
  - 测试先行（`gamedata` 的数据测试，读 `data/config`）：
    - [x] 4 门派、8 功法、32 个主动技能、5 境界、20 节点（CFG-CHK-002）
    - [x] 节点表四列与生成公式一致；修为表累计小时与设计一致
    - [x] 每个技能的灵力消耗等于统一公式的结果；预算在建议区间内或已登记例外
    - [x] 每条功法五个被动节点齐全；技能与终式的解锁节点与设计一致
    - [x] 状态字典 13 类齐全；属性上限表覆盖 `02_requirements/05`§10 的全部属性；四种场景的恢复预算与系数齐全
    - [x] 结算步骤顺序的签名与公式库内置顺序一致
    - [x] 录入值与 A、B 线 `testdata/` 期望文件逐项一致（用核对脚本，双方各出一份清单比较）
  - 实现：
    - [x] `data/config/` 下对应域的 YAML；数值按设计文档逐项录入，文件里只写出处的文档与节号，不抄说明文字
    - [x] 追赶、离线静修、月契修行加成各自的账户与乘区；自动战斗规则只写参数引用（追赶、离线、自动战斗已录；月契修行加成 ×1.10 由 `commerce/monthly_pass` 绑定，P0-D14）
  - 完成标准：测试通过；`make data-check` 对这些域零错误（`make data-check` 由 P0-D06 提供，录入时加载器的 Schema 校验零错误）

- [x] **P0-D09 正式数据录入二：装备模板、品质与资质、词条、套装与唯一、生产规则**（M；依赖 P0-D05）
  - 依据：`02_requirements/07`§2–§10；`02_requirements/21`§2、§3、§5、§6、§7、§9；`02_requirements/22`§1–§5、§7、§10；`06_data/04`§6；主数值表§6、§7、§8；NFR-MAINT-001
  - 测试先行：
    - [x] 8 部位、55 个基础模板（五境界各 11）、7 套装、8 件唯一（CFG-CHK-003）
    - [x] 每节点整套基础预算与三轴分配符合规定；二十节点基础属性由生成规则得出并与 B 线期望文件一致
    - [x] 22 类词条，每类的允许部位、五档数值、成本系数齐全
    - [x] 词条数量、档位、家族三张表覆盖全部品阶与八个部位（CFG-CHK-020）
    - [x] 七套装各阈值与八件唯一的定价校验通过（调用 P0-B06）
    - [x] 生产表只保存公式版本、基准序列、部位权重和规则枚举，不保存逐节点逐部位的成本格子
    - [x] 继承方向、打造产物节点、教学装分解产出三项符合 CFG-CHK-021
    - [x] 每个模板、套装、唯一的名称本地化键和图标资源 ID 唯一
  - 实现：
    - [ ] 对应域的 YAML；套装与唯一的来源清单照 `02_requirements/21`§6、§7（四个域的 YAML 已录；`set/sources` 引用怪物 id，随怪物模板在 P0-D10 录入）
    - [x] 图标资源 ID 按 `03_content/13`§2 的命名规则先占位登记，供 P0-D03 生成占位图
  - 完成标准：测试通过；`make data-check` 对这些域零错误；用正式配置算出的节点 20 整套 +12 成本与 BG-08 一致（`make data-check` 由 P0-D06 提供，录入时加载器 Schema 校验零错误；BG-08 由 TestD09ProdFormulaOnly 核对）

- [ ] **P0-D10 正式数据录入三：兽魂、怪物基础模板、掉落、PK 数值、税与估值、构筑目标**（M；依赖 P0-D05）
  - 依据：`02_requirements/08`§5–§16；`02_requirements/10`§2、§3、§7、§9、§10；`02_requirements/12`§4–§8；`02_requirements/11`§4、§7.4–§7.6；`02_requirements/24`§5；`02_requirements/23`§3、§5、§6、§7.3、§7.4；`06_data/04`§7、§8.1、§8.3、§10、§10.1；DEC-2026-019、DEC-2026-025
  - 测试先行：
    - [x] 6 物种、6 神通；合成上限与顶级来源资格（CFG-CHK-004）
    - [x] 40 个区域怪物模板与 3 个团队首领；属性一律引用节点公式，不手抄二十套数值（CFG-CHK-005 的数量与公式引用部分）
    - [x] 六个层级的抽取次数与成功率；装备品阶池八行、兽魂品质池五行，每行整数权重合计正确（CFG-CHK-006、CFG-CHK-020）
    - [x] 套装与唯一的来源过滤与 `02_requirements/21`§6、§7 一致；来源可达性枚举没有不可达与非法可达（调用 P0-A11）（set/sources 已录并与 A 线 pools.json 逐源一致；CFG-CHK-003 从配置绑定 loot.Params 调 EnumerateSources，来源行带 `variant`、按 FieldEvent 选行并合并全部匹配行后七套装、八唯一全部可达，ISS-116、DEC-2026-085）
    - [x] 罪恶、红名档位、罚没、掉魂率、抵押规则齐全；兽魂维修规则只写参数引用（CFG-CHK-016）
    - [x] 税率、估值表覆盖装备、兽魂、材料、碎片的全部品阶（CFG-CHK-024）
    - [x] 八条标准构筑引用的技能、套装、唯一、词条、物种 ID 全部存在；合格词条清单覆盖八条功法 × 八个部位（TestD10StandardBuilds；除青冥·杀伐外的七条合格清单为草稿，ISS-111）
    - [x] 刷新窗口与刷新池预算先录入数值；地图与刷新组的引用留到 P1、P2（TestD10SpawnWindows；洞天房组随 P4 洞天内容）
  - 实现：
    - [ ] 对应域的 YAML；怪物的行为、技能、资源字段在 P0 留空并把对象状态标为草稿，校验报告单列草稿对象数
    - [x] 构筑相关的十张表放 P0-S05 指定的位置（`data/config/combat/builds/`；生成脚本 `tools/datagen/d10b.py`）
  - 完成标准：测试通过；`make data-check` 对全部已录入的域零错误、零阻塞级告警（P0-G04）

- [ ] **P0-D11 `shj-sim` 框架、参数绑定与战斗类子命令**（M；依赖 P0-D08、P0-D09、P0-D10、P0-A16）
  - 交付：`server/cmd/shj-sim`、`server/internal/gamedata/bind`
  - 依据：`02_requirements/05`§13、§14；`02_requirements/04`§3.1、§9.1、§10；`02_requirements/23`§9；`07_qa/02`§4.1、§4.3；主数值表§9；DEC-2026-012、DEC-2026-037；FR-CLASS-001、FR-REALM-003
  - 测试先行：
    - [x] 参数绑定：从快照生成十个公式包的 `Params`，各自的 `Validate()` 通过；缺一张表时绑定失败并指出表名——十个包都已写绑定并与 A、B 线期望文件核对，正式配置下十个包全部校验通过（P0-D10c 集成：econ 读 ECO-REWARD-LEDGER-V1、ECO-CYCLE-V1 与 COMBAT-GRADUATION-TARGET-V1 的 G2/G3 P50；另有 `bind.Matrix` 读 COMBAT-MATRIX-V1）；未录入字段在 `Bundle.Gaps` 列出（econ 的 G1 停留占比与 2–8 小时夹取无参数，按 0 绑定）
    - [ ] 同一份公式在 `testdata` 参数与正式配置下结果一致：抽 TC-DMG-001、TC-CC-001、TC-REC-001、BG-07、BG-08 等十条在正式配置上重跑
    - [x] 同一命令、同一种子两次生成的报告逐字节相同（生成时间一行除外）——`server/cmd/shj-sim` 测试，现以 `cost` 验证；战斗类子命令等数据
    - [x] 每个失败或越线的格子带重放 ID；`shj-sim replay <ID>` 重现同一条事件流水——重放 ID 为 `<类型>:<格>:<场景种子>`，matrix、duel、rotation 每格都列，失败格进裁决清单；replay 输出事件流水与事件哈希（`sim/combat_test.go`、`cmd/shj-sim/combat_test.go`）
    - [x] `--override 键=值` 只影响本次运行，报告头列出全部覆盖项（覆盖走工作台同一套私有副本，`data/config` 不变）
    - [x] 128 格报告每格都有 `07_qa/02`§4.1 要求的九项记录；缺任何一项时生成失败——`sim.checkRecords`（DPS、3 秒峰值、EHP、5 秒恢复、60 秒控制、位移、资源曲线、TTK、失败原因）
  - 实现：
    - [x] 公共框架：读取快照、绑定参数、种子管理、并行执行、Markdown 与 JSON 两种输出（`server/internal/sim`、`server/cmd/shj-sim`）——并行按格分发、结果按序号归位，与调度无关；正式配置绑定功法机制（`bind.Timeline`：effects/status/skills/manuals＋`SKILL-MANUALS-V1` 节点作用技能 → `timeline.Mechanics`，与 `timelinetest` 逐项核对，差异三条见 A 线他方请求）；`bind.Matrix` 读职责（build_recommendation）、场景、对局档位与档位端（COMBAT-MATRIX-V1，04§3.1、07_qa/02§4.1）；`bind.MatrixRuler` 读标尺装备系数（23§6）、属性带、band_ratio_limit 与木桩目标（04§9、§9.1）
    - [ ] `shj-sim matrix`：遍历 P0-A16 的 128 格；PVE 每格不少于 30 个合法实例，每个实例不少于 200 个种子——128 格已用正式配置跑出（默认每格 200 种子，12 核约 20 秒）；每格只有 1 个标尺实例：合法实例生成要标尺词条部位、套装件位与神通数值，没有配置（ISS-118⑥）
    - [ ] `shj-sim duel`：八功法两两有序对局，覆盖 G1、G2、G3、属性带两端、近身与远距离两种开局；每格不少于 1000 场；输出胜率、时长的 P10、P50、P90、先手胜率、资源剩余；按短区间与长区间给出通过、观察线外、触及阻塞线——576 格 × 1000 场已跑（12 核 5 分 22 秒），单双号轮换先手；未做：远距离开局（距离无出处，ISS-118③）；资源列为灵力消耗（内核不输出剩余灵力）
    - [x] `shj-sim rotation`：八功法 60 秒木桩的持续输出比与御兽三轴判定——系数/秒、对 04§9.1 静态值偏差、对杀伐的持续 DPS 比与 04§9 目标；三轴因技能表缺位移字段机动全为 0，判“无法判定”进裁决清单（ISS-105）
    - [x] G3 对 G1 的每秒伤害比与有效生命比扫描——matrix 报告“G3/G1 比值”节，按 band_ratio_limit 判定；标尺不含词条、套装与魂（ISS-118⑥）
    - [x] 报告末尾列出“交主持人裁决”的清单：触及阻塞线的格子、观察线外的格子、与静态估算偏差超过 1% 的格子——偏差清单是木桩对 04§9.1 静态值（容差取 `table_tolerance_bps`）；对局对 04§3.1 表格只有金刚镜像一格有估算输入（ISS-102），未列
  - 完成标准：`make sim-combat` 生成三份报告；全量在 8 核机器上不超过 15 分钟；P0-G05 所需的数字都能在报告里找到

- [x] **P0-D12 `shj-sim` 成长与掉落蒙特卡洛**（M；依赖 P0-D11、P0-A11、P0-B02、P0-B04、P0-B10、P0-B11）
  - 依据：`02_requirements/06`§12.1；`02_requirements/10`§13.2；`02_requirements/07`§16.1；`02_requirements/08`§14、§18.1、§18.4；`07_qa/02`§6；主数值表§4、§11；`reviews/2026-11-27_round4_fix_log.md` 第四节；FR-LOOT-001、FR-LOOT-002、FR-CBT-006
  - 测试先行：
    - [x] 置信区间函数：用已知概率的假数据，理论值在区间内与区间外各一组，判断正确；不用四舍五入后的百分比比较
    - [x] 尾部池的抽样次数自动放大到命中期望不少于 1000
    - [x] 正式配置下的 150 杀手算与普通掉落期望（主数值表§11）
    - [x] 同一死亡事件，战斗流多消耗 10 次随机后重放：掉落与实例生成结果都不变（TC-RNG-001 的完整版本）
    - [x] 成长：纯在线每天 1.5 标准小时到化神圆满的 P50 与设计结论相差不超过 1 天
    - [x] 碎片供需模型在“死亡率为 0”时需求只剩洗练，在“无掉魂来源”时供给为 0
  - 实现：
    - [x] `shj-sim growth`：每天 0.5、1、1.5、2、4 有效小时，与手动、自动、离线、追赶的组合，输出每个节点到达时间的 P10、P50、P90
    - [x] `shj-sim loot`：按怪物层级、境界、场景、幸运分层，一百万次固定种子；输出实测值、理论值、99% 置信区间；装备生成一百万件与兽魂生成一千万资格样本的合法性统计
    - [x] 来源可达性报告：八件唯一、七套装、五品阶装备、五品阶兽魂、六类神通
    - [x] 待核项“兽魂碎片的供需”：各来源掉魂量乘分解产出为供给，维修与洗练为需求，按三种死亡率情景输出净流量与结论
  - 完成标准：`make sim-loot`、`make sim-growth` 生成报告；一百万次掉落模拟不超过 60 秒；P0-G06 所需的数字都能在报告里找到
  - 交付记录：十八层各一百万次死亡加一百万件装备生成、一千万兽魂资格样本，本机全量约 18 秒；157 项区间判定 2 项落在 99% 区间外（预期约 1.6 项，上界 5.3，报告“区间判定汇总”）；兽魂宝、仙、神品只经洞天场景池可达（洞天怪物 P1、P2 录入）；月契修为乘数未录入（commerce/monthly_pass），offline_pass 按 1.0 计；`tools/equipment_growth_validator.py` 不在 git 里，design-check 从主检出目录取

- [ ] **P0-D13 `make design-check` 接入、三方交叉核对与确定性报表**（M；依赖 P0-D09、P0-B07、P0-B09、P0-B11、P0-B13、P0-B15）
  - 依据：`02_requirements/22`§2–§9；`02_requirements/21`§3；`02_requirements/23`§6、§8；主数值表§3、§9、§10；`02_requirements/24`§5；`07_qa/02`§7.1；`reviews/2026-11-27_round4_fix_log.md` 第四节；FR-ECON-001、FR-ECON-002、FR-CRAFT-001；NFR-MAINT-006
  - 测试先行：
    - [x] 交叉核对脚本：用三份夹具（脚本的 JSON 输出、公式库期望文件、配置生成值）并人为改动其中一格，脚本报出差异并同时给出三方各自的值
    - [x] 设计文档目录不存在时，`make design-check` 给出“先执行 `make design-link`”的提示并以非零码退出，不静默通过；持续集成里该目标被跳过并写明原因
    - [x] `shj-sim cost` 的节点 20 整套强化、打造、重铸、分解、继承数字与 B 线期望文件一致
    - [x] `shj-sim ledger` 的五个大境界合计与 P0-B13 的期望一致
    - [ ] `shj-sim arbitrage` 在正式配置上报告“无正收益环”，在带人为正收益边的夹具上打印出那条环
  - 实现：
    - [x] `make design-check`：调用 `tools/equipment_growth_validator.py --json`，不修改该脚本；失败时原样显示它的报告
    - [x] `tools/crosscheck`：比较三方——该脚本从设计文档表格算出的值、A 与 B 线 `testdata/` 里的期望值、`shj-cfg doc` 从正式配置生成的值；覆盖成长锚点、装备基础属性、强化与生产成本、词条、品阶与资质、档位周期与构筑系数
    - [x] `shj-sim cost`：按节点、部位、等级输出强化、打造、重铸、分解、继承成本表
    - [x] `shj-sim repair-cap`：待核项“野生凡品魂的维修上限”——调用 P0-B11 的核对函数，按系统最低估值与若干假设市价两种口径输出是否超限及建议
    - [x] `shj-sim ledger`：各预算账户与任务子账的上限、实际占用和余量
    - [ ] `shj-sim arbitrage`：调用 `econ/arb` 并输出搜索规模与结论
  - 完成标准：本机 `make design-check` 通过且交叉核对差异为空（P0-G09）；四个子命令各生成一份报告
  - 交付记录：交叉核对 210 键（成长锚点、整套强化、打造、重铸、品阶 Q、档位强化占比）差异为空；词条、资质、构筑系数尚未进交叉核对；arbitrage 未做；配置侧由 `shj-sim crossvalues` 生成（不是 `shj-cfg doc`）

- [x] **P0-D14 `shj-sim` 毕业周期与 365 日经济模拟骨架**（M；依赖 P0-D12、P0-D13）
  - 依据：`02_requirements/23`§7、§10、§12；主数值表§5、§6、§9 第 4 条；`02_requirements/11`§11；`07_qa/02`§7.2；`reviews/2026-11-27_round4_fix_log.md` 第四节；FR-ECON-002、FR-CRAFT-001
  - 测试先行：
    - [x] 一万名虚拟角色、固定种子，两次运行结果相同
    - [x] 解析对照：只开普通野外、不交易、目标为单个指定部位时，仿真的 P50 与解析值相差不超过 2%
    - [x] 把装备抽取率从 2% 改为 3% 后，报告自动列出 G1、G2、G3 周期和灵石、材料流量的前后差异（BG-10）
    - [x] 强化占比的仿真结果与 P0-B15 的手算在同一口径下一致（CBT-B07）
    - [x] 365 日骨架的基准场景：每天的灵石存量变化等于铸币减消耗减税，资产存量变化等于掉落加打造产物减打造输入减分解减销毁；全程没有负余额
  - 实现：
    - [x] `shj-sim graduation`：虚拟角色逐小时推进，纳入部位重复、门派人口偏移、每日时长、单人与固定队、交易参与率、手动与自动比例、绑定传播、市场税（市场用简化的撮合模型，模型假设写在报告头）——按掉落事件推进（泊松流，团队首领按周上限排程），每次装备抽取的结果分布按 loot.Params 精确展开并与 loot.ResolveDeath 抽样对照；绑定传播、词条资质与兽魂条件、打造补位未纳入，报告头写明
    - [x] 每个档位输出：达成小时的 P10、P50、P90、P99；各来源占比；每个部位最后完成时间与卡槽原因；灵石与材料的新增、消耗、净库存
    - [x] 待核项“G2 的四件套在 30 小时内的可达性”：联合精英频次、套装替换率和交易参与率，输出达成小时分布与是否满足目标
    - [x] 待核项“G3 六件套周期”：同口径输出，并列出团队首领每周次数上限的影响
    - [x] `shj-sim economy`：365 日骨架——场景配置的读取、每日循环、账本输出格式；P0 只实现一个基准场景，其余场景在 P5 填
    - [x] 门禁用的全量运行为一百万名虚拟角色
  - 完成标准：`make sim-graduation`、`make sim-economy` 生成报告；一百万名虚拟角色的全量运行不超过 30 分钟；四条待核项中的两条在本任务有结论，另两条在 P0-D12、P0-D13（P0-G08）
  - 交付记录：`server/internal/sim/graduation*.go`、`economy*.go`、`scenarios/economy_baseline.yaml`，`bind.GraduationBands`/`GraduationBossCaps`（build_band 装备条件、COMBAT-MATRIX 参与人数、weekly_rare_reward_cap）。一百万名虚拟角色全量本机约 23 秒。基准场景 G1 五境界 P50 0.60/1.75/1.75/1.75/1.75 小时（目标 2/3/6/8/8，均 PASS；炼气受强化 24 份限制）；G2 P50 超过 1500 小时上限（目标 30），G3 P50 1186 小时（目标 120）；强化占比设计口径 30.0%/20.8%/11.3%/9.1%/12.2%、G2 22.9%、G3 22.5%，均在红线内。365 日骨架基准场景每日账本闭合、无负余额；最后 30 天回收率 0（P0 只有强化与市场税两类消耗）。待核项 G2 四件套、G3 六件套均不满足，结论交主持人。顺带：月契修为乘区改从 `commerce/monthly_pass` 绑定，1.5 小时离线加月契到化神圆满 P50 63→59 天（设计约 58 天）

- [ ] **P0-D15 数值工作台计算接口**（M；依赖 P0-D11、P0-D12、P0-D13、P0-D14、P0-S06）
  - 交付：`server/internal/gmapi/calc`、`server/cmd/shj-workbench`
  - 依据：`docs/tasks/README.md`§7；`AGENTS.md`§4“数值与公式”；`02_requirements/05`§14；NFR-SEC-004、NFR-OBS-001
  - 测试先行：
    - [ ] P0-S06 定义的每个接口一条“请求到响应”的期望，数字与公式库期望文件一致（例：伤害接口对标准样例返回 106 与 159）——伤害、治疗护盾、控制、属性面板（节点 5 青冥 66/1440/30）、装备生成、强化与生产（BG-08 1147/13764/55056）、兽魂、风险已接（正式配置测试）；技能消耗（rules/skill，`include_manual_output` 等 shj-sim rotation）、掉落模拟（rules/loot，同步抽样，上限二十万次）、奖励总账（rules/econ，化神 800r、任务子账、BUD-ACHIEVE 0/0）已接（正式配置测试，P0-D10c 集成）；成长时间（shj-sim growth）、待核项（维修上限、碎片供需，P0-D14 补 G2 四件套、G3 六件套）、毕业周期与参数覆盖后重算（shj-sim graduation、economy，任务接口）已接，奖励总账补装备分量（未设上限）与 BUD-COMP（不计自然预算，DEC-2026-087）；对局时长（`sim.DuelOne`，同步，上限两万场，远距离开局答 NOT_IMPLEMENTED）、战斗矩阵（`sim.MatrixCells`，任务）、技能 `include_manual_output`（`sim.ManualOutputs`）已接（`calc/combatsim_test.go`）
    - [x] 每个响应带配置哈希、公式版本、种子
    - [x] 参数覆盖只在本次请求生效：带覆盖请求之后再发同一请求不带覆盖，结果恢复；`data/config` 的文件哈希不变
    - [x] 非法输入返回 P0-S06 的错误码，不崩溃；模糊测试十万个随机请求体
    - [x] 耗时长的计算（战斗矩阵、毕业周期）返回任务 ID，可查询进度与结果；同样的输入与种子命中已有结果——战斗矩阵已接（任务键为配置哈希、种子、覆盖与每格场数，`run_id` 即任务 ID，进度按格）；毕业周期、参数覆盖后重算已接（任务键为方法、配置哈希、种子与请求体，进度按档位）
    - [x] 五十个并发请求的结果与串行一致（带 `-race`）
    - [x] 服务只监听配置指定的地址；没有配置时拒绝启动，不默认监听全部网卡
  - 实现：
    - [ ] 每个接口把请求转成公式库或 `shj-sim` 库函数的调用，不含任何计算逻辑——已接的接口只调用 rules/realm、attr、item、forge、soul、pk、skill、loot、econ（掉落模拟的置信区间是统计口径，不是玩法公式）
    - [x] 启动时加载配置快照并跑一遍校验，校验状态可由接口查询
    - [x] 访问日志带请求 ID 与配置哈希
  - 完成标准：测试通过；`curl` 调伤害接口能得到试玩清单第 2 步的数字
  - 补漏（2026-11-29，C12 进度说明 #1～#9）：属性面板用 `target_crit_resist_bps` 经 `combat.CritTerms` 给暴击的 `versus_target_value`；装备生成支持固定资质与强制词条（先按种子生成，再换资质与词条、基础份额回到起始值，走 `item.FitBudget`），不给门派时取任一门派模板；掉落模拟二十万次以内同步，二十万到一百万次走任务；风险接口按 `pk.Caves` 逐座报价（`pk.QuoteCollateral`，`econ.Valuer`），P0 配置里 `pk.Caves` 为空表，八座洞天待录入；对局时长对所有格标 `static_estimate_unavailable`（04§3.1 估算输入不在配置，ISS-102）；战斗矩阵 `report_url` 可下载完整报告；奖励总账的任务子账读 B 线期望文件（`-quest-occupancy`／`SHJ_QUEST_OCCUPANCY`，与 shj-sim ledger 同一份，部署镜像带上）；任务命中已完成的缓存时首个响应带结果；待核项碎片供需补输入口径

- [ ] **P0-D16 数值工作台网页与上线**（M；依赖 P0-D15、P0-C03）
  - 交付：`ops/`
  - 依据：`docs/tasks/README.md`§7；`AGENTS.md`§4、§7；本阶段 `README.md` 的试玩清单；NFR-UX-003
  - 测试先行（vitest）：
    - [x] 每个表单把输入编码成 P0-S06 的请求体；单位换算（百分比与万分比、秒与毫秒）往返不丢精度
    - [x] 每个结果区有加载、空、正常、错误、禁用五种状态的渲染测试
    - [x] 静态检查：`ops/src` 里没有玩法数值常量，也不导入 `data/config`；页面上的每个数字都来自接口响应
    - [x] 参数覆盖面板：打开时页面顶部一直显示“当前为覆盖结果”
  - 实现：
    - [x] 页面：首页（配置版本与校验状态）、伤害、属性上限、治疗与恢复、控制、境界与面板、技能、装备生成、强化与生产、兽魂、掉落模拟、风险、对局时长、战斗矩阵、毕业周期、奖励总账、待核项（另加成长时间页，P0-D12；覆盖差异页，P0-D14）
    - [x] 每页显示配置哈希、公式版本、种子，并能把本次输入输出复制成一段文本
    - [x] 样式用 `web/src/styles/tokens.css` 的同一套变量；不做手机适配；不打进玩家包
    - [x] `make deploy` 把工作台接口与网页部署到开发机，端口取 `deploy/PORTS.md`
  - 完成标准：在开发机上能按试玩清单走完 20 步（端到端脚本由 P0-C12 编写，在 P0-G10 验收）
  - 补漏（2026-11-29，C12 进度说明 #6、#7、#9）：战斗矩阵页加格子总览（判定用颜色、线型与文字标记区分通过、越观察线、触及阻塞线，点开看分项指标，下载完整报告）；任务命中缓存时首个响应已是完成但不含结果，页面再用 GetJob 取一次；结果表的布尔列缺省格显示为否（proto3 不输出 false）；对局时长显示“无静态估算”
  - 补漏（2026-11-29，试玩第 14、15 步数据）：①八座 PK 洞天录入临时表 `pk/caves`（档位与区域境界，ISS-127；DEC-2026-101 后迁至 CFG-WORLD 的 `world/caves`，主键 `map_id`），`bind` 读成 `pk.Caves`，风险接口逐座报价 1000、1415、4243、6000、18000、25456、108000、108000；②04§3.1 输入齐全的 G1 中 金刚镜像一格录入 COMBAT-MATRIX-V1 `estimate.*` 并绑定，对局时长接口给静态估算 50.158 秒（表中 50.2），别的格仍标“无静态估算”；③账本页标“任务子账为暂用数据”，技术债登记 ISS-128（P2-D07 移除）；e2e 第 14、15 步去掉 fixme

## 他方请求

| 日期 | 请求方 | 内容 | 状态 |
|---|---|---|---|

- 2026-11-28 主持人（P0-S08）：Schema 校验库选定后，同时校验 `data/schema/testcase/` 的两份 Schema 与样例，以及仓库里所有 `*.testcase.yaml`、`*.loadout.yaml`，接进 `make data-check`。格式说明见 `data/schema/testcase/README.md`。——已在 P0-D06 接入（`shj-cfg check` 同时校验，`make data-check`）。
- 2026-11-28 C 线（P0-C01）：`make check` 里的 TypeScript 步骤请调用 `pnpm -C web check`（检查规则、两套 tsconfig 的类型检查、vitest、正式构建；P0-C02 合入后同一入口还跑包体积预算），`make e2e` 调用 `pnpm -C e2e test`（P0-C12 提供）。——已在 P0-D01 接入。
- 2026-11-28 C 线（P0-C04）：`web` 已声明 `@bufbuild/protobuf`，`web/src` 开始导入 `web/src/gen/shj`。请让 `gen-ensure` 在 `web/src/gen/shj` 缺失时也执行 `make gen`，否则已有检出（Go 与 ops 生成物都在）跑 `make check` 时 web 类型检查会因缺生成物失败。——已处理（gen-ensure 检查 web/src/gen/shj）。
- 2026-11-28 C 线（P0-C06）：请在 `web/public/packs/manifest.json` 加一个顶层字段 `build`（资源包内容的哈希，任何文件变化都变）。客户端构建时记下它，运行时清单的 `build` 与之不一致就提示刷新，并用它给资源地址加版本参数，避免用到浏览器缓存里的旧图（P0-C06 测试先行第 4 条）。没有这个字段时客户端跳过检查。——已处理（manifest.json 顶层 `build`，16 位内容哈希）。
- 2026-11-28 B 线（DEC-2026-079 测试口径）：`make check` 请在现有带 `-race` 的 Go 测试之外加一步不带 `-race` 的大样本检验，例如 `go -C server test -count=1 -run 'TestGenerateMillionSample|TestGenerationDistribution' ./internal/rules/item/ ./internal/rules/soul/`（不带 -race 约 15 秒）。原因：B04/B05 的装备生成与 B10 的兽魂生成按构建标签区分样本量，`-race` 下只跑十万件冒烟（`sample_race_test.go`），一百万件的完整分布检验只在不带 `-race` 时跑（`sample_norace_test.go`）；现在 `make check` 只跑 `-race`，完整检验不会被执行。——已处理（make check 的 check-go-norace：不带 -race 跑整个 internal/rules）。
- 2026-11-28 D 线 P0-D06/D07 → D 线正式数据录入（P0-D08～D10，P0-D04 域的 Schema）：①CFG-CHK-017 按 Schema 上的 `x-when: {<判别字段>: [取值]}` 检查按类型必填，请给 `pk/bounty_rules.guild_public`（只对 GUILD_PUBLIC）与 `realm/breakthrough_tokens.sources[]` 的 `price_ref`、`weekly_limit_ref`（只对商店来源）加上标注（写法见 `data/schema/social/guild_warehouse_rules.schema.yaml`）；②`loot/quality_pools.source_type` 请用 `data/schema/_common/check_targets.yaml` 的九个码（ISS-104），兽魂 `monster_templates.rank` 的团队首领码用 `TEAM_BOSS`。
- 2026-11-28 D 线 P0-D11（参数绑定）→ D 线数据：绑定缺下列参数，按建议键名加即可被读到（`server/internal/gamedata/bind`）：①`SKILL-SKILLS-V1`：`mana.hp_ratio_weight`(_count)、`mana.hard_control_per_second_fp`、`mana.displacement_per_metre_fp`、`mana.light_function_fp`、`mana.heavy_function_fp`、`mana.peak_window_ms`（04§4.1、§9.2；缺峰值窗口时 skill.Params 不能校验，挡住战斗仿真）、`displacement.max_single`、`displacement.max_finisher`(_m，05§10.3)、`cooldown.cdr_exempt_groups`（05§10.4）；`skill/skills` 缺单次位移距离、冷却组、治疗护盾占比、控制时长（ISS-105）。②新参数集 `LUCK-EQUIP-V1`（07§10.1）：`per_point_bps`、`cap_bps`、`max_luck`、`boosted_quality`、`donor_quality`(_id)、`ordinary_tiers`(层级码列表 NORMAL、RARE…)；缺它 loot.Params 不能校验，挡住掉落仿真与 CFG-CHK-003 来源可达。③`LOOT-LOOT-PROFILES-V1`：`stone_base_min`、`stone_base_max`、`stone_min`（11§4）、`<层级>.essence_bps`、`<层级>.essence_qty`、`normal.vendor_discount`、`top_grade_tiers`、`rare_species_tiers`、`instance_no_soul_tiers`（层级码同 loot_profiles 的 id 大写）。④`ECO-VALUATION-RULES-V1`：`vendor.base`、`vendor.min`、`vendor.cap`（24§7.1、DEC-2026-044；缺它 CFG-CHK-007 显示等数据）。⑤econ 的灵石来源上限与期望（00§3）、修为账户（00§3.3）、预算账户与任务子账、各境界停留时长、标准奖励向量（00§3.4）、档位周期参数（00§9、23§7）没有表或参数集，econ.Params 不能校验，CFG-CHK-015 的 `econ.CheckBundle` 不运行。⑥`set/effects` 定价分量（ISS-083、103）、`affix/affixes` 成本系数与场景条件、兽魂被动条件（SOUL_PVE 只对凶兽）、宗门魂与游侠魂的绑定状态、兽魂神通数值分量没有字段。⑦`pk/scene_rules` 全为草稿，pk.Scenes 为空。——逐项处理（P0-D10c，`formal/d10c_test.go`）：①已录 `mana.*` 六项（04§9.2、§4.1）与 `displacement.max_single`=6 米、`max_finisher`=8 米（05§10.3）；`cooldown.cdr_exempt_groups` 缺原文（冷却组无机器码，ISS-117）；技能表缺字段仍是 ISS-105。②已录 `LUCK-EQUIP-V1`（`loot/params/`，07§10.1；`ordinary_tiers`=NORMAL、RARE 对 A 线夹具）。③已录 `stone_base_min/max`=3/5、`stone_min`=1、`normal.vendor_discount`=1、六个层级的 `essence_bps/qty`、`top_grade_tiers`、`rare_species_tiers`、`instance_no_soul_tiers`（11§4、10§10.1、§10.2、08§11.2）。④已录 `vendor.base/min/cap`=2/1/2（24§7.1、DEC-2026-044）。⑤已录 `ECO-REWARD-LEDGER-V1`（灵石来源、修为账户、预算账户、任务子账两档、停留小时、R_i）与 `ECO-CYCLE-V1`（材料流量、强化占比红线、逐档审计、供给），键名与 B 线 `rules/econ/testdata` 对应，**绑定需改成读这两个参数集**（`bind/econ.go` 的 `econMissing` 仍写死缺口）；装备分量上限、ACHIEVE、COMP 缺原文（ISS-114）。⑥缺字段与缺原文，未录（ISS-083、103、112、117）。⑦已转正：`pk/scene_rules` 十行 `status: active`（`respawn_rule_id`、`extraction_rule_id` 的占位 ID 对应的表待 P4，开发模式只告警，ISS-106）。另录 `COMBAT-MATRIX-V1`（矩阵与对局时长参数，ISS-115）。**阻塞**：装备掉落绑定可用后 CFG-CHK-003 开始运行，因绑定把 `t03` 的实例版与野外事件版来源行合并，`uni_sword_soul` 判为不可达，`make data-check` 阻塞（ISS-116，需 A 线与绑定改，数据不动）。——集成（P0-D10c）已处理：[x] ISS-116 `loot.SetSource`、`UniqueSource` 加 `Variant`，按 `DeathEvent.FieldEvent` 选行并合并全部匹配行，可达性枚举两版，绑定带 `variant`，`make data-check` 通过；[x] ④ vendor 已读到（`TestEconBindsFromFormalConfig`）；[x] ⑤ `bind/econ.go` 改读 ECO-REWARD-LEDGER-V1、ECO-CYCLE-V1，econ.Params 校验通过；[x] COMBAT-MATRIX-V1 由 `bind.Matrix` 读；[x] DEC-2026-085：BUD-ACHIEVE 灵石、材料上限 0、确需资源占 BUD-SOCIAL，BUD-COMP 不计自然预算不设上限，`cooldown.cdr_exempt_groups`=PUBLIC、SAVE、TRIGGER、CONSUMABLE；[x] 工作台技能、掉落、奖励总账三个接口接到公式库。
- 2026-11-28 A 线（DEC-2026-089 内核补齐）→ D 线数据：时间轴已能表达功法节点的打断返还、命中数护盾、坚守与金身结束护盾、节点增益与毒经筑基禁疗加成（`gamedata/bind/nodes.go`），但下列节点在 `SKILL-MANUALS-V1` 没有作用技能，按 04§5.3–§8.3 原文补 `node.<效果ID>.skill_ids` 即可绑定：`qmj_sha_yuanying`[qmj_s1]、`qmj_qing_yuanying`[qmj_q1]、`zyw_jin_lianqi`[zyw_a2]、`zyw_jin_zhuji`[zyw_a2]、`zyw_xue_huashen`[zyw_x2]、`bcd_du_zhuji`[bcd_a3]。补后删去 `bind/timeline_test.go` 的 knownMechDiffs 里 zyw_jin、bcd_du 三条。另：①`wly_f1_slow` 的减速量写在 `MOVE_SPEED_BONUS` 正值，绑定暂按 `MOVE_SPEED` 乘（1−30%）解释，请在 06_data/04 定口径；②范围技能 `max_targets` 为空（qmj_a1、zyw_x2、wly_a2、wly_f1、bcd_a1、兽魂）时内核按命中全部敌人处理，如有上限请补值。
