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
		MoveSpeed       int64 `json:"move_speed_mm_s"`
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
