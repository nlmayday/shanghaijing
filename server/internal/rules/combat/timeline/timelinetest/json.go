package timelinetest

type kernelFile struct {
	TickHz int        `json:"tick_hz"`
	Combat combatJSON `json:"combat"`
	Skill  skillJSON  `json:"skill"`
	Anchor struct {
		AtkMin          int64 `json:"atk_min"`
		AtkMax          int64 `json:"atk_max"`
		HP              int64 `json:"hp"`
		Def             int64 `json:"def"`
		K               int64 `json:"k"`
		CritBPS         int64 `json:"crit_bps"`
		CritMultBPS     int64 `json:"crit_mult_bps"`
		MP              int64 `json:"mp"`
		MPRegenBPS      int64 `json:"mp_regen_bps"`
		BasicIntervalMS int64 `json:"basic_interval_ms"`
	} `json:"anchor"`
}

type combatJSON struct {
	FormulaVersion string `json:"formula_version"`
	ConfigHash     string `json:"config_hash"`
	CritCapBPS     int64  `json:"crit_cap_bps"`
	Scenes         []struct {
		Scene          string `json:"scene"`
		DamageFP       int64  `json:"damage_fp"`
		HealFP         int64  `json:"heal_fp"`
		LifestealFP    int64  `json:"lifesteal_fp"`
		SelfEffectFP   int64  `json:"self_effect_fp"`
		RecoveryCapBPS int64  `json:"recovery_cap_bps"`
	} `json:"scenes"`
	Heal struct {
		RecoveryWindowMS      int64 `json:"recovery_window_ms"`
		PVPSelfEffectFP       int64 `json:"pvp_self_effect_fp"`
		ShieldSingleCapBPS    int64 `json:"shield_single_cap_bps"`
		ShieldTotalCapBPS     int64 `json:"shield_total_cap_bps"`
		LifestealSecondaryBPS int64 `json:"lifesteal_secondary_bps"`
		AreaFalloffWindowMS   int64 `json:"area_falloff_window_ms"`
		AreaFalloff           []struct {
			FromSeq   int   `json:"from_seq"`
			FactorBPS int64 `json:"factor_bps"`
		} `json:"area_falloff"`
	} `json:"heal"`
	Control struct {
		DRStepsBPS               []int64 `json:"dr_steps_bps"`
		DRResetMS                int64   `json:"dr_reset_ms"`
		MinControlMS             int64   `json:"min_control_ms"`
		InterruptibleWindupMinMS int64   `json:"interruptible_windup_min_ms"`
		PlayerCastStability      int     `json:"player_cast_stability"`
		BossCastStability        int     `json:"boss_cast_stability"`
		OnInterruptMPCostBPS     int64   `json:"on_interrupt_mp_cost_bps"`
		OnInterruptCooldownBPS   int64   `json:"on_interrupt_cooldown_bps"`
	} `json:"control"`
	Statuses []struct {
		ID               string   `json:"id"`
		Category         string   `json:"category"`
		Stack            string   `json:"stack"`
		Dispel           string   `json:"dispel"`
		End              []string `json:"end"`
		DRGroup          string   `json:"dr_group"`
		InterruptPower   int      `json:"interrupt_power"`
		SuperArmorImmune bool     `json:"super_armor_immune"`
		MaxStacks        int      `json:"max_stacks"`
		KnockbackMM      int64    `json:"knockback_distance_mm"`
		KnockbackMS      int64    `json:"knockback_window_ms"`
	} `json:"statuses"`
	Triggers struct {
		MaxDepth      int   `json:"max_depth"`
		DefaultICDMS  int64 `json:"default_icd_ms"`
		MinICDMS      int64 `json:"min_icd_ms"`
		RatePerWindow int   `json:"rate_per_window"`
		RateWindowMS  int64 `json:"rate_window_ms"`
	} `json:"triggers"`
}

type skillJSON struct {
	FormulaVersion          string `json:"formula_version"`
	CooldownReductionCapBPS int64  `json:"cooldown_reduction_cap_bps"`
	MinCooldownMS           int64  `json:"min_cooldown_ms"`
	AttackSpeedCapBPS       int64  `json:"attack_speed_cap_bps"`
	BasicIntervalFloorMS    int64  `json:"basic_interval_floor_ms"`
	MaxDisplacementMM       int64  `json:"max_displacement_mm"`
	FinisherDisplacementMM  int64  `json:"finisher_displacement_mm"`
	MaxResource             int64  `json:"max_resource"`
}

type gainJSON struct {
	Skills        []string `json:"skills"`
	HitsPerStack  int      `json:"hits_per_stack"`
	Stacks        int      `json:"stacks"`
	RequireTarget string   `json:"require_target"`
	AfterSkills   []string `json:"on_take_hit_after"`
	WindowMS      int64    `json:"window_ms"`
	WhileBuff     string   `json:"while_buff"`
	MinDamageBPS  int64    `json:"min_damage_bps"`
}

type consumeJSON struct {
	Skill          string `json:"skill"`
	Mode           string `json:"mode"`
	MinStacks      int    `json:"min_stacks"`
	GroupBPS       int64  `json:"group_bps"`
	GroupPerStack  int64  `json:"group_per_stack_bps"`
	CoefPerStackFP int64  `json:"coef_per_stack_fp"`
	CoefOverFP     int64  `json:"coef_override_fp"`
	WithoutFP      int64  `json:"without_fp"`
	Require        bool   `json:"require"`
}

type mechanicsJSON struct {
	Resources []struct {
		Status     string        `json:"status"`
		OnTarget   bool          `json:"on_target"`
		DurationMS int64         `json:"duration_ms"`
		TickMS     int64         `json:"tick_interval_ms"`
		TickCoefFP int64         `json:"tick_coef_fp"`
		Gains      []gainJSON    `json:"gains"`
		Consumes   []consumeJSON `json:"consumes"`
	} `json:"resources"`
	Cooldowns []struct {
		OnHit         string `json:"on_hit"`
		RequireTarget string `json:"require_target"`
		Reduce        string `json:"reduce"`
		AmountMS      int64  `json:"amount_ms"`
		ICDMS         int64  `json:"icd_ms"`
	} `json:"cooldowns"`
	Skills []struct {
		Skill    string `json:"skill"`
		SingleFP int64  `json:"single_target_fp"`
	} `json:"skills"`
	Distance []struct {
		MinMM    int64 `json:"min_mm"`
		MaxMM    int64 `json:"max_mm"`
		FactorFP int64 `json:"factor_fp"`
	} `json:"distance"`
	Buffs []struct {
		ID            string `json:"id"`
		Skill         string `json:"skill"`
		Status        string `json:"status"`
		OnTarget      bool   `json:"on_target"`
		OnHit         bool   `json:"on_hit"`
		Stat          string `json:"stat"`
		Kind          string `json:"kind"`
		Value         int64  `json:"value"`
		DurationMS    int64  `json:"duration_ms"`
		PVPSelfScale  bool   `json:"pvp_self_scale"`
		RequireTarget string `json:"require_target"`
	} `json:"buffs"`
	ManaRefunds []struct {
		Status    string `json:"status"`
		MinStacks int    `json:"min_stacks"`
		MaxMPBPS  int64  `json:"max_mp_bps"`
		ICDMS     int64  `json:"icd_ms"`
	} `json:"mana_refunds"`
	Shields []struct {
		Skill      string `json:"skill"`
		MinTargets int    `json:"min_targets"`
		AfterBuff  string `json:"after_buff"`
		Consume    string `json:"consume"`
		MaxHPBPS   int64  `json:"max_hp_bps"`
		DurationMS int64  `json:"duration_ms"`
		ICDMS      int64  `json:"icd_ms"`
	} `json:"shields"`
	Interrupts []struct {
		Skill       string `json:"skill"`
		MPCostBPS   int64  `json:"mp_cost_bps"`
		CooldownBPS int64  `json:"cooldown_bps"`
	} `json:"interrupts"`
}

type manualJSON struct {
	Name   string  `json:"name"`
	Static float64 `json:"static"`
	Basic  struct {
		ID         string `json:"id"`
		IntervalMS int64  `json:"interval_ms"`
		CoefFP     int64  `json:"coef_fp"`
	} `json:"basic"`
	Bar []struct {
		ID            string `json:"id"`
		CooldownMS    int64  `json:"cd_ms"`
		WindupMS      int64  `json:"windup_ms"`
		CoefFP        int64  `json:"coef_fp"`
		Cost          int64  `json:"cost"`
		Hits          int    `json:"hits"`
		Interruptible bool   `json:"interruptible"`
		MaxTargets    int    `json:"max_targets"`
		Shape         string `json:"shape"`
	} `json:"bar"`
	AssumeTarget []string      `json:"assume_target"`
	DistanceMM   int64         `json:"distance_mm"`
	Mechanics    mechanicsJSON `json:"mechanics"`
}

type manualsFile struct {
	Manuals []manualJSON `json:"manuals"`
}
