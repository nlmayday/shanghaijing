package attr

import "testing"

// DEC-2026-092, 05 §2.1: a slow is a negative MOVE_SPEED_BONUS source; the
// bonus goes negative (down to −100%, where the speed is 0) and the
// effective move speed is MOVE_SPEED × (1 + MOVE_SPEED_BONUS), floored. The
// combat cap still bounds the bonus from above.
func TestNegativeMoveSpeedBonus(t *testing.T) {
	p := Params{FormulaVersion: "f1", CapVersion: "c1", Caps: []StatCap{{Stat: StatMoveSpeedBonus, Basis: CapAbsolute, Permanent: 2000, Combat: 5000}}}
	base := []Source{
		{ID: "body", Stat: StatMoveSpeed, Kind: KindFixed, Layer: LayerPermanent, Raw: 5000},
		{ID: "boots", Stat: StatMoveSpeedBonus, Kind: KindFixed, Layer: LayerPermanent, Raw: 1000},
	}
	agg, err := Aggregate(p, LayerCombat, base, Context{PanelVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	slow := func(v int64) Source {
		return Source{ID: "slow@a", Group: "slow", Stat: StatMoveSpeedBonus, Kind: KindFixed, Layer: LayerCombat, Raw: v}
	}
	for _, c := range []struct {
		slow, bonus, speed int64
	}{{-3000, -2000, 4000}, {-15000, -10000, 0}, {9000, 5000, 7500}} {
		got, err := WithCombatSources(p, agg.Snapshot, []Source{slow(c.slow)}, Context{})
		if err != nil {
			t.Fatal(err)
		}
		if v := stat2(t, got, StatMoveSpeedBonus); v != c.bonus {
			t.Errorf("slow %d: move speed bonus %d, want %d", c.slow, v, c.bonus)
		}
		if v := EffectiveMoveSpeed(got); v != c.speed {
			t.Errorf("slow %d: effective move speed %d, want %d", c.slow, v, c.speed)
		}
	}
	if v := EffectiveMoveSpeed(agg.Snapshot); v != 5500 {
		t.Errorf("no slow: effective move speed %d, want 5000 × 110%% = 5500", v)
	}
	var bare Snapshot
	i, _ := StatMoveSpeed.Index()
	bare.Values[i] = 5000
	got, err := WithCombatSources(Params{}, bare, []Source{slow(-3000)}, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if v := EffectiveMoveSpeed(got); v != 3500 {
		t.Errorf("bare panel under a 30%% slow: %d, want 5000 × 70%% = 3500", v)
	}
}

// DEC-2026-129①: the effective move speed is MOVE_SPEED × (1 + bonus),
// then capped by the MOVE_SPEED cap of the snapshot's layer
// (cap.move_speed.*); the stat-level MOVE_SPEED cap stays. A slow is not
// affected by the cap.
func TestEffectiveMoveSpeedCapped(t *testing.T) {
	p := Params{FormulaVersion: "f1", CapVersion: "c1", Caps: []StatCap{
		{Stat: StatMoveSpeed, Basis: CapAbsolute, Permanent: 8000, Combat: 8000},
		{Stat: StatMoveSpeedBonus, Basis: CapAbsolute, Permanent: 2000, Combat: 6000},
	}}
	for _, c := range []struct {
		base, bonus, want int64
	}{
		{5000, 6000, 8000},  // 5000 × 160% = 8000, unchanged
		{6000, 6000, 8000},  // 6000 × 160% = 9600, capped at 8000
		{6000, -3000, 4200}, // slow: 6000 × 70% = 4200, below the cap
		{9000, 0, 8000},     // stat-level cap still holds
	} {
		src := []Source{
			{ID: "body", Stat: StatMoveSpeed, Kind: KindFixed, Layer: LayerPermanent, Raw: c.base},
			{ID: "buff", Stat: StatMoveSpeedBonus, Kind: KindFixed, Layer: LayerCombat, Raw: c.bonus},
		}
		agg, err := Aggregate(p, LayerCombat, src, Context{PanelVersion: 1})
		if err != nil {
			t.Fatal(err)
		}
		if v := EffectiveMoveSpeed(agg.Snapshot); v != c.want {
			t.Errorf("base %d bonus %d: effective %d, want %d", c.base, c.bonus, v, c.want)
		}
		got, err := WithCombatSources(p, agg.Snapshot, nil, Context{})
		if err != nil {
			t.Fatal(err)
		}
		if v := EffectiveMoveSpeed(got); v != c.want {
			t.Errorf("base %d bonus %d after WithCombatSources: %d, want %d", c.base, c.bonus, v, c.want)
		}
	}
}
