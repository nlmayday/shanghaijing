# proto/shj/v1

归属：共享（合同任务）；`world*.proto` 归 A，`account/asset/social/econ*.proto` 归 B，`gm/config*.proto` 归 D。

协议定义。Go 与 TypeScript 代码由 `make gen` 生成（接线由 P0-D01 完成），生成物不进 git。`common.proto` 只在合同任务里改。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

## 文件

| 文件 | 内容 | 首版 |
|---|---|---|
| `common.proto` | 消息信封 `Envelope`、错误码 `ErrorCode`、`ErrorReply`、握手与心跳 | P0-S06 |
| `gm_calc.proto` | 数值工作台服务 `CalcService`、覆盖重算、异步任务、待核项 | P0-S06 |
| `gm_calc_types.proto` | 工作台公共类型（`CalcContext`、`CalcMeta`、`ParamOverride` 等）、配置状态与目录；单位约定与 ID 写法 | P0-S06 |
| `gm_calc_combat.proto` | 伤害、治疗与护盾、控制、属性面板、技能 | P0-S06 |
| `gm_calc_item.proto` | 装备生成、强化与生产、兽魂、掉落模拟 | P0-S06 |
| `gm_calc_sim.proto` | 对局时长、战斗矩阵、成长时间、毕业周期、奖励总账、罪恶与抵押 | P0-S06 |

## 约定

- 每个 `.proto` 文件不超过 800 行，超了按领域拆分。
- 包名 `shj.v1`，全部文件共用一个 Go 包：`go_package = "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1;pb"`。
- `buf lint` 用 STANDARD 规则（仓库根目录 `buf.yaml`），`buf breaking` 用 FILE 规则。
- 演进（`05_technology/01` §3 第 6 条）：字段和枚举值只增不改；已发布的编号不复用、不改语义；退役的编号用 `reserved` 封住。将来要启用的编号段只在注释里写分段，不写 `reserved`，因为 `reserved` 发布后不能删除。
- 枚举第 0 个值一律是 `<枚举名>_UNSPECIFIED`，表示“未填”，服务端按参数非法处理。
- `Envelope.payload` 的编号分段：10–99 公共，100–999 世界与战斗（A），1000–1999 账号、资产、经济、社会（B），2000–2999 GM（D）。`ErrorCode` 的分段：1–999 公共，1000–1999 A，2000–2999 B，3000–3999 D。
- 序号与确认号按连接、按方向各自计数，从 1 开始；请求 ID 由客户端生成，重连重发时不变，服务端回复原样带回。
- 心跳间隔、断线判定时长、单帧上限由握手响应下发，取自配置，客户端不写死。

## 数值与单位

金额和概率不用浮点（`AGENTS.md` §4）。字段名后缀表明单位：

| 后缀 | 含义 |
|---|---|
| `_bps` | 万分比，10000 = 100% |
| `_fp` | 定点倍率，10000 = 1.0 |
| `_micro` | 百万分之一，1000000 = 1 个所述单位；用于设计要求不取整的值和统计量 |
| `_ms` / `_mm` | 毫秒 / 毫米 |
| `_amount` | 灵石或材料的整数数量 |
| `realm_radicand` | 境界倍率的被开方数（1、2、4、8、16） |

`double` 只用于战斗公式的浮点中间值（`02_requirements/05` §3.2），旁边同时给出取整后的整数结果。

## 工作台计算接口

- HTTP + JSON，只监听开发机内网端口（`deploy/PORTS.md`）。路由 `POST /shj.v1.CalcService/<方法名>`，请求体与响应体是对应消息的 protojson（字段名 lowerCamelCase，64 位整数编码为字符串）；出错时返回 HTTP 4xx/5xx 和 `ErrorReply`。不用 `google.api.http` 注解，避免引入外部依赖。
- 每个响应带 `CalcMeta`：配置版本与哈希、公式版本、实际使用的种子、随机流版本、生效的覆盖项。
- 参数覆盖放在 `CalcContext.overrides`，只在本次请求内生效，不写回 `data/config`，不改变已加载快照的哈希。键是参数引用串 `param:<参数集ID>/<参数键>`（`data/README.md` §6），值是与该参数 `value` 同形状的 JSON 字面量。
- 耗时长的计算（掉落模拟、对局仿真、战斗矩阵、毕业周期、覆盖重算）可以先返回 `JobInfo`，再用 `GetJob` 取进度与结果；同样的输入与种子命中已有任务。
- 以 `_id` 结尾的字符串字段取配置表某行 `id` 的原值（小写，`data/README.md` §4）；`scene_type`、`dr_group`、`stage`、`stat_id` 等枚举值照设计文档原样大小写（`data/README.md` §3）。字段到表的对照写在 `gm_calc_types.proto` 文件头；可选值由 `GetCatalog` 列出。
