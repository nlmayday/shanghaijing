package check

// Entry is one line of the 06_data/04§16 check catalog.
type Entry struct {
	ID    string
	Level Level
	Title string
}

// Catalog is 06_data/04§16 in order: id, failure level and what it checks.
var Catalog = []Entry{
	{"CFG-CHK-001", LevelBlocking, "ID 唯一、引用存在、类型匹配、无任务循环"},
	{"CFG-CHK-002", LevelBlocking, "4 门派/8 功法/32 技能、5 境界/20 节点"},
	{"CFG-CHK-003", LevelBlocking, "8 部位/55 模板/7 套装/8 唯一、EPU 守恒"},
	{"CFG-CHK-004", LevelBlocking, "6 兽魂/6 神通、顶级来源和合成禁区"},
	{"CFG-CHK-005", LevelBlocking, "40 区域怪/3 团队首领、地图与行为引用"},
	{"CFG-CHK-006", LevelBlocking, "过滤后概率池、整数权重和掉落次数"},
	{"CFG-CHK-007", LevelBlocking, "配方/商店/回购/税费无正收益闭环"},
	{"CFG-CHK-008", LevelBlocking, "30 主线/35 支线/35 悬赏/4 试炼、奖励唯一"},
	{"CFG-CHK-009", LevelHigh, "五区八洞天坐标、入口/复活/撤离合法"},
	{"CFG-CHK-010", LevelHigh, "35 服务 NPC、商品、价格、限购和服务引用"},
	{"CFG-CHK-011", LevelHighMedium, "本地化/视觉/音频引用与关键资源状态"},
	{"CFG-CHK-012", LevelBlocking, "SKU、地区、未成年、退款与批准版本"},
	{"CFG-CHK-013", LevelBlocking, "config hash、change/validation/approval 齐全"},
	{"CFG-CHK-014", LevelBlocking, "历史实例、任务、订单和客户端兼容策略"},
	{"CFG-CHK-015", LevelBlocking, "奖励包预算 ID、任务子账、预计资格/领取与 budget_vector 齐全；渡劫引物包向量全 0"},
	{"CFG-CHK-016", LevelBlocking, "auto_battle_rules、soul_repair_rules 只含参数引用"},
	{"CFG-CHK-017", LevelBlocking, "§10、§10.1 各表按类型必填集完整，state_machine_ref 可解析"},
	{"CFG-CHK-018", LevelBlocking, "公共赐福与付费 SKU 不含资源、掉率、战斗字段；付费修为只允许月契乘区与离线日上限"},
	{"CFG-CHK-019", LevelHigh, "anti_cheat_rules 至少两档速度窗口，auto_punish=false"},
	{"CFG-CHK-020", LevelBlocking, "品阶池每个来源类型恰一行且权重合法；词条三表覆盖全部品阶与部位"},
	{"CFG-CHK-021", LevelBlocking, "继承 SAME_OR_UP；打造 MIN_INPUT；教学装分解与祭品价值为 0；团队首领按有资格人数缩放"},
	{"CFG-CHK-022", LevelHigh, "免费容量、突破加成与付费扩展不重叠；挂单上限不超最大值；成就不授予容量或市场权限"},
	{"CFG-CHK-023", LevelBlocking, "离线静修、追赶、月契修行加成各用独立账户"},
	{"CFG-CHK-024", LevelBlocking, "系统最低估值表覆盖全部可直接交易资产类别与品阶；表外资产拒绝直接交易与非存入者提取"},
	{"CFG-CHK-025", LevelHigh, "刷新池有 budget_id 且不随人数缩放、spawn_node 在怪物节点区间内；实例规则时限、无人销毁与到时处理齐全"},
	{"CFG-CHK-026", LevelHigh, "sanction_limits 与 comp_policy 齐全：处罚时限不超上限，标准补偿不可手填且只含修为与灵石"},
}
