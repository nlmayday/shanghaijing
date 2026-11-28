package check

// Extra check ids: required by the design to reject a release but not in the
// numbered catalog (P0-D06).
const (
	ExtraTriggerCycle = "CFG-X-TRIGGER-CYCLE"
	ExtraSafety       = "CFG-X-SAFETY"
	ExtraSkillBudget  = "CFG-X-SKILL-BUDGET"
)

// Default returns the registry of every implemented, waiting and disabled
// check.
func Default() *Registry {
	r := New()
	for _, c := range firstBatch() {
		r.Register(c)
	}
	for _, c := range secondBatch() {
		r.Register(c)
	}
	return r
}

func entry(id string) Entry {
	for _, e := range Catalog {
		if e.ID == id {
			return e
		}
	}
	return Entry{ID: id, Level: LevelBlocking}
}

func numbered(id string, domains []string, run func(*Context) []Finding, pending ...string) Check {
	e := entry(id)
	return Check{ID: id, Title: e.Title, Level: e.Level, Domains: domains, Run: run, Pending: pending}
}

func withRequires(c Check, req func(*Context) string) Check {
	c.Requires = req
	return c
}

// firstBatch is P0-D06.
func firstBatch() []Check {
	return []Check{
		numbered("CFG-CHK-001", nil, checkRefs,
			"任务循环：随任务域在 P0-D07 接入",
			"参数取值形状（标量、列表、映射键集合）：Schema 尚无形状标注，只检查存在与后缀类型",
			"目标表没有 Schema 的引用（monster/behaviors）不检查：随 CFG-CHK-005 行为引用一起启用"),
		numbered("CFG-CHK-002", []string{"realm", "class", "skill"}, checkCounts),
		numbered("CFG-CHK-003", []string{"item", "affix", "set"}, checkEquipment,
			"套装与唯一效果定价（P0-B06 item.CheckEffectPricing）：已接入，绑定 item.Params 的 gamedata/bind（P0-D11）交付前不运行",
			"唯一装备的完整来源可达枚举（P0-A11 loot.EnumerateSources）：等 gamedata/bind 绑定 loot.Params（P0-D11）；现检查来源表登记与境界匹配"),
		numbered("CFG-CHK-004", []string{"soul"}, checkSouls),
		numbered("CFG-CHK-005", []string{"monster"}, checkMonsters,
			"怪物行为引用：P0 未启用，等怪物行为表录入（P1）",
			"怪物地图引用：P0 未启用，等地图与刷新组录入（P1、P2）"),
		numbered("CFG-CHK-006", []string{"loot"}, checkLootPools),
		withRequires(numbered("CFG-CHK-007", []string{"prod"}, checkArbitrage,
			"商店、回购、税费的边：由后续阶段经 arb.EdgeSource 接入"), requireForge),
		numbered("CFG-CHK-013", nil, checkIdentity),
		numbered("CFG-CHK-016", []string{"realm", "soul"}, checkParamOnly),
		numbered("CFG-CHK-020", []string{"loot", "affix"}, checkPoolCoverage),
		numbered("CFG-CHK-021", []string{"prod", "loot"}, checkProduction),
		numbered("CFG-CHK-023", []string{"realm", "commerce"}, checkAccounts),
		numbered("CFG-CHK-024", []string{"eco"}, checkValuation),
		{ID: ExtraTriggerCycle, Title: "派生触发链不能回到自身（02_requirements/05§8.1；调用 P0-A06 combat.ValidateTriggerGraph）",
			Level: LevelBlocking, Domains: []string{"skill", "set", "soul"}, Run: checkTriggerCycle, Extra: true},
		{ID: ExtraSafety, Title: "任一配置数值不超过 64 位安全阈值（CBT-B08；num.CheckSafe）",
			Level: LevelBlocking, Run: checkSafety, Extra: true,
			Pending: []string{"结算中间值的阈值由公式库在运行时检查（P0-A02），配置层只检查录入值"}},
		{ID: ExtraSkillBudget, Title: "技能预算越界且未登记例外（调用 P0-A08 skill.BudgetCheck）", Level: LevelBlocking, Extra: true,
			Disabled: "配置没有技能预算区间表、技能的预算类别与例外登记字段（ISS-105）"},
	}
}

// secondBatch is P0-D07.
func secondBatch() []Check {
	return []Check{
		numbered("CFG-CHK-008", []string{"quest"}, checkQuests),
		numbered("CFG-CHK-009", []string{"world"}, checkWorld,
			"点位与边界的形状为临时写法（ISS-110），P1 定地图数据格式后改读 data/maps"),
		numbered("CFG-CHK-010", []string{"npc"}, checkNPCs),
		withRequires(numbered("CFG-CHK-011", nil, checkText), requireText),
		numbered("CFG-CHK-012", []string{"commerce"}, checkSKUs,
			"未成年规则与批准版本：sku 没有对应字段（ISS-110），补字段后接入"),
		{ID: "CFG-CHK-014", Title: entry("CFG-CHK-014").Title, Level: entry("CFG-CHK-014").Level,
			Disabled: "需要运行库：历史实例、任务、订单在业务库里，由有资产数据的阶段实现"},
		numbered("CFG-CHK-015", []string{"quest", "activity"}, checkBundles,
			"任一分量超子账或预算上限（P0-B13 econ.CheckBundle）：等 gamedata/bind 绑定 econ.Params"),
		numbered("CFG-CHK-017", nil, checkTyped,
			"P0-D04 域的表（pk/bounty_rules.guild_public、realm/breakthrough_tokens.sources[] 的商店字段）还没有 x-when 标注"),
		numbered("CFG-CHK-018", []string{"commerce"}, checkPaid),
		numbered("CFG-CHK-019", []string{"govern"}, checkAntiCheat),
		numbered("CFG-CHK-022", []string{"account"}, checkCapacity),
		numbered("CFG-CHK-025", []string{"world"}, checkSpawnAndInstances),
		numbered("CFG-CHK-026", []string{"govern", "liveops"}, checkSanctionsAndComp),
	}
}
