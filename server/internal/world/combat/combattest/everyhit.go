package combattest

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// castKey is one caster's skill.
type castKey struct {
	caster api.EntityID
	skill  api.SkillID
}

// submitted records an accepted cast of skill by caster, in order.
func (f *fixture) submitted(caster api.EntityID, skill api.SkillID) {
	k := castKey{caster, skill}
	if !slices.Contains(f.castKeys, k) {
		f.castKeys = append(f.castKeys, k)
	}
}

// AssertEverySkillHits fails the test naming each caster's skill that was
// cast but settled no hit (its own row or an effect row of its casts),
// apart from the skills in except (DEC-2026-143: "施放>0但命中=0" is an
// alarm unless the scenario makes the miss legal).
func (f *fixture) AssertEverySkillHits(except ...api.SkillID) {
	f.tb.Helper()
	var silent []string
	for _, k := range f.castKeys {
		if slices.Contains(except, k.skill) || f.hitBy(k) {
			continue
		}
		silent = append(silent, fmt.Sprintf("%s by %d", k.skill, k.caster))
	}
	if len(silent) > 0 {
		f.fatalf("cast but never hit: %s", strings.Join(silent, ", "))
	}
}

// hitBy reports whether k's caster settled a hit of k's skill.
func (f *fixture) hitBy(k castKey) bool {
	for _, h := range f.hits {
		if h.Source == k.caster && h.Ref.Skill == k.skill {
			return true
		}
	}
	return false
}
