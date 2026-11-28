package sim

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// hasGroup reports whether any panel stat carries a source of the group.
func hasGroup(p attr.Panel, g attr.Group) bool {
	for _, s := range p.Stats {
		for _, d := range s.Sources {
			if d.Group == g {
				return true
			}
		}
	}
	return false
}

func setPieces(lo build.Loadout, set build.SetID) int {
	n := 0
	for _, e := range lo.Equipment {
		if e.SetID == set {
			n++
		}
	}
	return n
}

// The G2 镇岳·金刚 ruler wears the 4-piece 玄武镇山 set (DEC-2026-092) whose
// effects reach the panel as set sources, and the standard souls of 23 §5
// (玄武 natal, 饕餮 second active) as soul abilities.
func TestRulerG2ZhenyueWearsFourPieceSetAndSouls(t *testing.T) {
	e := formalCombat(t)
	c, err := e.fighter("zyw_jin", "G2", endMid, "a", 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := setPieces(c.Loadout, "set_zy"); n != 4 {
		t.Errorf("G2 zyw_jin set_zy pieces = %d, want 4", n)
	}
	if !hasGroup(c.Panel, item.SourceGroupSet) {
		t.Error("G2 zyw_jin panel has no set source")
	}
	var ids []build.SkillID
	for _, a := range c.SoulAbilities {
		ids = append(ids, a.SkillID)
	}
	if !slices.Equal(ids, []build.SkillID{"soul_xuanwu", "soul_taotie"}) {
		t.Errorf("G2 zyw_jin soul abilities = %v, want soul_xuanwu, soul_taotie", ids)
	}
	if len(c.Loadout.Souls) != 3 || c.Loadout.Souls[0].Grade != "bao" || c.Loadout.Souls[2].ActiveEnabled {
		t.Errorf("G2 souls = %+v", c.Loadout.Souls)
	}
}

// G3 血煞 wears 玄武 4 + 归藏守心 3 (23 §5): both sets reach their thresholds.
func TestRulerG3XueshaMixedSets(t *testing.T) {
	e := formalCombat(t)
	c, err := e.fighter("zyw_xue", "G3", endMid, "a", 0)
	if err != nil {
		t.Fatal(err)
	}
	if setPieces(c.Loadout, "set_zy") != 4 || setPieces(c.Loadout, "set_gd") != 3 {
		t.Errorf("G3 zyw_xue pieces zy %d gd %d", setPieces(c.Loadout, "set_zy"), setPieces(c.Loadout, "set_gd"))
	}
	if len(c.Loadout.Souls) < 2 || c.Loadout.Souls[1].Grade != "xian" || c.Loadout.Souls[1].SourceCategory != build.SoulCategory(soul.CategoryWild) {
		t.Errorf("G3 souls = %+v, want a wild xian second active", c.Loadout.Souls)
	}
}

// With an affix tier the ruler affixes land on their slots at that tier and
// reach the panel as affix sources.
func TestRulerAffixesOnSlots(t *testing.T) {
	e := formalCombat(t)
	row := e.Loadout.Affixes["G3"]["OUTPUT_KITE"]
	row.Tier = 3
	e.Loadout.Affixes["G3"]["OUTPUT_KITE"] = row
	c, err := e.fighter("qmj_sha", "G3", endMid, "a", 0)
	if err != nil {
		t.Fatal(err)
	}
	var weapon []build.AffixID
	total := 0
	for _, p := range c.Loadout.Equipment {
		total += len(p.Affixes)
		for _, a := range p.Affixes {
			if p.Slot == "weapon" {
				weapon = append(weapon, a.AffixID)
			}
			if a.Tier != 3 || a.Value <= 0 {
				t.Errorf("%s %s tier %d value %d", p.Slot, a.AffixID, a.Tier, a.Value)
			}
		}
	}
	if total != 16 || !slices.Equal(weapon, []build.AffixID{"aff_atk", "aff_percent_pen", "aff_atk_speed"}) {
		t.Errorf("G3 qmj_sha affixes total %d weapon %v", total, weapon)
	}
	if !hasGroup(c.Panel, item.SourceGroupAffix) {
		t.Error("panel has no affix source")
	}
}

// The 60 s dummy is 04 §9.1 口径 (strict 3 slots, no souls, no sets).
func TestRotationBodyHasNoSouls(t *testing.T) {
	e := formalCombat(t)
	c, err := e.rotationFighter("qmj_sha", "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.SoulAbilities) != 0 || hasGroup(c.Panel, item.SourceGroupSet) {
		t.Errorf("rotation body souls %d", len(c.SoulAbilities))
	}
}

// The report states what is assembled and lists only what really is not.
func TestRulerGapNotes(t *testing.T) {
	e := formalCombat(t)
	notes := strings.Join(e.gapNotes(), "\n")
	if strings.Contains(notes, "没有装配") {
		t.Errorf("stale note: %s", notes)
	}
	// DEC-2026-096: ruler affix tiers and standard soul passives are assembled.
	for _, gone := range []string{"词条档位", "标准魂被动"} {
		if strings.Contains(notes, gone) {
			t.Errorf("stale note %q:\n%s", gone, notes)
		}
	}
}

// DEC-2026-096: every standard soul carries the passive of its manual and slot.
func TestRulerSoulsCarryPassives(t *testing.T) {
	e := formalCombat(t)
	want := map[build.ManualID][]build.PassiveID{"qmj_sha": {"SOUL_ATK", "SOUL_ATK", "SOUL_ATK"},
		"bcd_du": {"SOUL_HEAL", "SOUL_HEAL", "SOUL_MP"}, "wly_feng": {"SOUL_TENACITY", "SOUL_MP", "SOUL_TENACITY"}}
	for m, ids := range want {
		souls, err := e.rulerSouls(m, "G3")
		if err != nil {
			t.Fatal(err)
		}
		if len(souls) != len(ids) {
			t.Fatalf("%s: %d souls, want %d", m, len(souls), len(ids))
		}
		for i, s := range souls {
			if s.PassiveAffix != ids[i] {
				t.Errorf("%s soul %d: PassiveAffix %q, want %q", m, i, s.PassiveAffix, ids[i])
			}
		}
	}
}
