package check

// Extra check ids: required by the design to reject a release but not in the
// numbered catalog (P0-D06).
const (
	ExtraTriggerCycle = "CFG-X-TRIGGER-CYCLE"
	ExtraSafety       = "CFG-X-SAFETY"
	ExtraSkillBudget  = "CFG-X-SKILL-BUDGET"
	ExtraStatusStacks = "CFG-X-STATUS-STACKS"
	ExtraMaxTargets   = "CFG-X-SKILL-MAX-TARGETS"
	// ExtraMapSource and ExtraMapRefs: map source files and configuration
	// references to their points and areas (P1-S05, DEC-2026-107③).
	ExtraMapSource = "CFG-X-MAP-SOURCE"
	// ExtraMonsterAsset: monster asset_bundle_id follows the template id (ISS-155②).
	ExtraMonsterAsset = "CFG-X-MONSTER-ASSET"
	ExtraMapRefs      = "CFG-X-MAP-REFS"
	// ExtraNPCAsset: an NPC's optional asset_bundle_id follows its npc_id.
	ExtraNPCAsset = "CFG-X-NPC-ASSET"
	// P1-D06: stage scope list, telegraph shape against hit geometry, map
	// bake product against the pinned navmesh version and hash.
	ExtraStageScope     = "CFG-X-STAGE-SCOPE"
	ExtraSkillTelegraph = "CFG-X-SKILL-TELEGRAPH"
	ExtraMapBake        = "CFG-X-MAP-BAKE"
	// ExtraNetTimeouts: net.request_timeout_ms below net.disconnect_timeout_ms (DEC-2026-116).
	ExtraNetTimeouts = "CFG-X-NET-TIMEOUTS"
	// ExtraBasicTiming: a basic attack's windup plus recovery fits in its
	// attack interval (P1-S07, DEC-2026-148②).
	ExtraBasicTiming = "CFG-X-BASIC-TIMING"
	// ExtraAssetTx: the asset transaction parameters agree with each other
	// and resolve an unknown commit before the client's request timeout
	// (P2-B04, DEC-2026-168①).
	ExtraAssetTx = "CFG-X-ASSET-TX"
	// ExtraCodeReuse: a code list reuses existing enums; each code names its
	// source enum or is a declared new code (ISS-401, 总指挥 2026-12-30).
	ExtraCodeReuse = "CFG-X-CODE-REUSE"
	// ExtraTestRename: the GM test character rename settings name readable
	// test names that pass account/names (总指挥 2026-12-08).
	ExtraTestRename = "CFG-X-TEST-RENAME"
	// ExtraHPRegenRealm: the low realm HP recovery bonus's node cap is a
	// realm node (ISS-360, 总指挥 2026-12-27).
	ExtraHPRegenRealm = "CFG-X-HP-REGEN-REALM"
	// ExtraReconcile: the asset reconciliation's expiry grace is its own
	// key, present with the asset kernel and not shorter than the buyback
	// sweep (ISS-396③).
	ExtraReconcile = "CFG-X-RECONCILE"
	// ExtraSkillAnim: skills.anim (the cast's sprite action) only on a
	// monster skill (总指挥 2026-12-31).
	ExtraSkillAnim = "CFG-X-SKILL-ANIM"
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
	for _, c := range p2s02Batch() {
		r.Register(c)
	}
	for _, c := range potionBatch() {
		r.Register(c)
	}
	for _, c := range lootOwnershipBatch() {
		r.Register(c)
	}
	for _, c := range questNPCBatch() {
		r.Register(c)
	}
	for _, c := range interactGroupBatch() {
		r.Register(c)
	}
	for _, c := range escortBatch() {
		r.Register(c)
	}
	for _, c := range personalUnitBatch() {
		r.Register(c)
	}
	for _, c := range observationBatch() {
		r.Register(c)
	}
	for _, c := range objectivePrereqBatch() {
		r.Register(c)
	}
	for _, c := range questTriggerBatch() {
		r.Register(c)
	}
	for _, c := range factionViewBatch() {
		r.Register(c)
	}
	for _, c := range questAggroBatch() {
		r.Register(c)
	}
	for _, c := range spawnBandBatch() {
		r.Register(c)
	}
	for _, c := range p2d08Batch() {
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

// scoped attaches the stage-scope 尚无数据 notes of P1-D06 to a check.
func scoped(c Check, notes func(*Context) []string, moved func(Finding) bool) Check {
	c.Scoped, c.NoDataFinding = notes, moved
	return c
}

func withRequires(c Check, req func(*Context) string) Check {
	c.Requires = req
	return c
}

// firstBatch is P0-D06.
func firstBatch() []Check {
	return []Check{
		scoped(numbered("CFG-CHK-001", nil, checkRefs,
			"任务循环：随任务域在 P0-D07 接入",
			"参数取值形状（标量、列表、映射键集合）：Schema 尚无形状标注，只检查存在与后缀类型",
			"目标表没有 Schema 的引用（monster/behaviors）不检查：随 CFG-CHK-005 行为引用一起启用"), nil, scopedNoDataRefs),
		scoped(numbered("CFG-CHK-002", []string{"realm", "class", "skill"}, checkCounts), noDataCounts, nil),
		numbered("CFG-CHK-003", []string{"item", "affix", "set"}, checkEquipment,
			"套装与唯一效果定价（P0-B06 item.CheckEffectPricing）：已接入 gamedata/bind；set/effects 没有定价分量字段（ISS-083、ISS-103），分量录入前判不出越线"),
		numbered("CFG-CHK-004", []string{"soul"}, checkSouls),
		scoped(numbered("CFG-CHK-005", []string{"monster"}, checkMonsters,
			"怪物行为引用：P0 未启用，等怪物行为表录入（P1）",
			"怪物地图引用：P0 未启用，等地图与刷新组录入（P1、P2）"), noDataMonsters, nil),
		numbered("CFG-CHK-006", []string{"loot"}, checkLootPools),
		withRequires(numbered("CFG-CHK-007", []string{"prod"}, checkArbitrage,
			"税费的边：随市场阶段经 arb.EdgeSource 接入（商店与回购的边 P2-D06 已接入 gamedata/checkbind）"), requireForge),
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
		{ID: ExtraStatusStacks, Title: "叠层状态（stack_rule=LAYERS）必填 max_stacks（DEC-2026-081；原文没写上限的行告警）；HIGHEST 状态不能标换图保留（ISS-273②，较弱实例随换图带走之前）",
			Level: LevelBlocking, Domains: []string{"skill"}, Run: checkStatusStacks, Extra: true},
		{ID: ExtraMaxTargets, Title: "范围类技能（shape 不是 NONE、SINGLE）必填 max_targets（DEC-2026-091）",
			Level: LevelBlocking, Domains: []string{"skill"}, Run: checkMaxTargets, Extra: true},
		{ID: ExtraSkillBudget, Title: "技能预算越界且未登记例外（调用 P0-A08 skill.BudgetCheck）", Level: LevelBlocking, Extra: true,
			Domains: []string{"skill"}, Run: checkSkillBudget, Requires: requireSkill,
			Pending: []string{"位移距离、治疗护盾占比、自盾、控制时长：技能表没有字段（ISS-105），只检查系数与冷却区间"}},
	}
}

// secondBatch is P0-D07.
func secondBatch() []Check {
	return []Check{
		scoped(numbered("CFG-CHK-008", []string{"quest"}, checkQuests), noDataQuests, nil),
		scoped(numbered("CFG-CHK-009", []string{"world"}, checkWorld,
			"点位越界与重叠：坐标在地图源文件（DEC-2026-107③），只在 shj-cfg check 读入 data/maps 时检查；运行时加载器跳过"), noDataWorld, nil),
		scoped(numbered("CFG-CHK-010", []string{"npc"}, checkNPCs), noDataNPCs, nil),
		scoped(withRequires(numbered("CFG-CHK-011", nil, checkText), requireText), noDataText, nil),
		numbered("CFG-CHK-012", []string{"commerce"}, checkSKUs,
			"未成年规则与批准版本：sku 没有对应字段（ISS-110），补字段后接入"),
		{ID: "CFG-CHK-014", Title: entry("CFG-CHK-014").Title, Level: entry("CFG-CHK-014").Level,
			Disabled: "需要运行库：历史实例、任务、订单在业务库里，由有资产数据的阶段实现"},
		numbered("CFG-CHK-015", []string{"quest", "activity"}, checkBundles,
			"任一分量超子账或预算上限（P0-B13 econ.CheckBundle）：gamedata/bind 已绑定奖励总账（ECO-REWARD-LEDGER-V1，ISS-114 暂放参数集）；奖励包表随任务、活动域录入后接入"),
		numbered("CFG-CHK-017", nil, checkTyped,
			"P0-D04 域的表（pk/bounty_rules.guild_public、realm/breakthrough_tokens.sources[] 的商店字段）还没有 x-when 标注"),
		numbered("CFG-CHK-018", []string{"commerce"}, checkPaid),
		numbered("CFG-CHK-019", []string{"govern"}, checkAntiCheat),
		numbered("CFG-CHK-022", []string{"account"}, checkCapacity),
		numbered("CFG-CHK-025", []string{"world"}, checkSpawnAndInstances),
		numbered("CFG-CHK-026", []string{"govern", "liveops"}, checkSanctionsAndComp),
		{ID: ExtraMonsterAsset, Title: "怪物模板的 asset_bundle_id 等于 MON_<模板 ID 去下划线大写>_DEFAULT_SPRITE_V001（ISS-155②）；写了 art_id 时是同一对象的 ART 资源（图鉴图）",
			Level: LevelBlocking, Domains: []string{"monster"}, Run: checkMonsterAssets, Extra: true},
		{ID: ExtraNPCAsset, Title: "NPC 的 asset_bundle_id（可选）等于 CHR_NPC<npc_id 去 npc_ 前缀和下划线大写>_DEFAULT_SPRITE_V001",
			Level: LevelBlocking, Domains: []string{"npc"}, Run: checkNPCAssets, Extra: true},
		{ID: ExtraMapSource, Title: "地图源文件：Schema、map_id 与目录名、地图内 ID 唯一、样例期望文件的哈希（data/maps/README.md §2.5）",
			Level: LevelBlocking, Run: checkMapSources, Requires: requireMaps, Extra: true},
		{ID: ExtraStageScope, Title: "阶段范围清单：清单里的门派、技能、怪物、地图都在配置里，归属互相一致，资源 ID 合法（P1-D06）",
			Level: LevelBlocking, Run: checkStageScope, Requires: requireScope, Scoped: rosterExtras, Extra: true},
		{ID: ExtraSkillTelegraph, Title: "技能预警形状与命中几何一致：fx_telegraph_circle/sector/line 对应 CIRCLE/SECTOR/LINE 并带齐几何字段（DEC-2026-114）",
			Level: LevelBlocking, Domains: []string{"skill"}, Run: checkSkillTelegraph, Extra: true},
		{ID: ExtraSkillAnim, Title: "技能施法动作 anim（怪物精灵图集的动作名，随 CastStarted.anim 下发）只能写在怪物技能（monster_owner 非空）上（总指挥 2026-12-31）",
			Level: LevelBlocking, Domains: []string{"skill"}, Run: checkSkillAnim, Extra: true},
		{ID: ExtraMapBake, Title: "范围内地图：烘焙无阻塞问题（含出生点、复活点两两可达），导航网格版本与烘焙产物哈希同阶段范围清单一致（P1-D06、DEC-2026-111）",
			Level: LevelBlocking, Run: checkMapBake, Requires: requireBake, Extra: true},
		{ID: ExtraMapRefs, Title: "配置引用的地图点位与区域存在且类型匹配，maps 行与地图源文件一致（DEC-2026-107③；data/maps/README.md §6）",
			Level: LevelBlocking, Run: checkMapRefs, Requires: requireMaps, Extra: true},
		{ID: ExtraNetTimeouts, Title: "网络参数：请求超时 net.request_timeout_ms 小于断线判定 net.disconnect_timeout_ms（DEC-2026-116）",
			Level: LevelBlocking, Domains: []string{"world"}, Run: checkNetTimeouts, Extra: true},
		{ID: ExtraAssetTx, Title: "资产事务参数：结果保留期长于提交超时；提交超时加未知结果的查询重试在客户端请求超时 net.request_timeout_ms 之内（P2-B04，DEC-2026-168①）",
			Level: LevelBlocking, Domains: []string{"account", "world"}, Run: checkAssetTx, Extra: true},
		{ID: ExtraCodeReuse, Title: "分类码复用现有枚举：x-code-sources 所列码都在来源枚举里，其余码列在 x-new-codes 且不与别表枚举重名（ISS-401，总指挥 2026-12-30）",
			Level: LevelBlocking, Run: checkCodeReuse, Extra: true},
		{ID: ExtraBasicTiming, Title: "普攻起手：门派普攻的提交时刻加后摇不超过普攻间隔下限，怪物技能不超过其阶层攻击间隔（DEC-2026-148②）",
			Level: LevelBlocking, Domains: []string{"skill", "monster"}, Run: checkBasicTiming, Extra: true},
		{ID: ExtraTestRename, Title: "GM 测试角色改名：新名前缀属于可读前缀；前缀与字池只用汉字、字池不重复；新名字数在 account/names 的长度范围内（总指挥 2026-12-08）",
			Level: LevelBlocking, Domains: []string{"liveops", "account"}, Run: checkTestRename, Extra: true},
		{ID: ExtraHPRegenRealm, Title: "低境界脱战回血加成：world_runtime.hp_regen_low_realm_max_node 不超过 realm/realm_nodes 的最高节点（ISS-360，总指挥 2026-12-27）",
			Level: LevelBlocking, Domains: []string{"world", "realm"}, Run: checkHPRegenRealm, Extra: true},
		{ID: ExtraReconcile, Title: "资产对账参数：配置了资产事务参数时 RECONCILE-V1 必须存在；到期宽限 reconcile.expiry_grace_ms 不短于回购清理间隔 asset_tx.cleanup_interval_ms（ISS-396③）",
			Level: LevelBlocking, Domains: []string{"account"}, Run: checkReconcile, Extra: true},
	}
}
