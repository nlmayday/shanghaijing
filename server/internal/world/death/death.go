// Package death is the runtime death and basic respawn of P1 (P1-A15;
// 02_requirements/09 §7 第 4 条, 12 §10 第一句, 05_technology/02 §11,
// FR-CBT-001): an entity whose HP reaches zero is locked out of every
// further damage, heal, move and skill, walks the technical contract's
// death states and, for players, waits to respawn at the map's nearest
// respawn point with the configured share of HP and MP.
//
// P1 keeps the states in memory only and runs no death transaction: the
// death transaction (death_event_id, commit, retries, review hold), the
// loss settlement (12 §7) and the respawn protection (12 §10's 8 s) are
// implemented in P4. The protection fields of pk/respawn_rules are read
// there, not here (DEC-2026-106④). Every function runs on the map loop.
package death

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Configuration the respawn reads (pk/respawn_rules).
const (
	rulesTable  = "pk/respawn_rules"
	defaultRule = "respawn_default"
	// pointNearest is respawn_point_rule NEAREST_ACTIVE_CAMP.
	pointNearest = "NEAREST_ACTIVE_CAMP"
)

// Errors.
var (
	ErrConfig  = errors.New("death: invalid respawn rules")
	ErrIllegal = errors.New("death: illegal life state transition")
)

// Rules are the respawn rules P1 uses: the share of maximum HP and MP a
// respawn restores (restore_bps_ref).
type Rules struct {
	Restore num.BPS
}

// RulesFrom reads the default row of pk/respawn_rules.
func RulesFrom(src bind.Source) (Rules, error) {
	for _, r := range src.ActiveRows(rulesTable) {
		if id, _ := r["id"].(string); id != defaultRule {
			continue
		}
		if rule, _ := r["respawn_point_rule"].(string); rule != pointNearest {
			return Rules{}, fmt.Errorf("%w: respawn_point_rule %q", ErrConfig, rule)
		}
		ref, _ := r["restore_bps_ref"].(string)
		v, err := bind.Resolver{Src: src}.Int(ref)
		if err != nil {
			return Rules{}, fmt.Errorf("death: %w", err)
		}
		if v <= 0 || v > num.BPSScale {
			return Rules{}, fmt.Errorf("%w: restore %d bps", ErrConfig, v)
		}
		return Rules{Restore: num.BPS(v)}, nil
	}
	return Rules{}, fmt.Errorf("%w: no %s row %s", ErrConfig, rulesTable, defaultRule)
}

// transitions are the legal moves of 05_technology/02 §11: ALIVE →
// DYING_LOCKED → DEATH_COMPUTED → DEATH_COMMITTED → RESPAWNABLE → ALIVE,
// and the commit failure branch.
var transitions = map[entity.LifeState][]entity.LifeState{
	entity.LifeAlive:             {entity.LifeDyingLocked},
	entity.LifeDyingLocked:       {entity.LifeDeathComputed},
	entity.LifeDeathComputed:     {entity.LifeDeathCommitted, entity.LifeDeathCommitFailed},
	entity.LifeDeathCommitFailed: {entity.LifeDeathComputed, entity.LifeDeathReviewHold},
	entity.LifeDeathReviewHold:   {entity.LifeDeathCommitted, entity.LifeDeathVoided},
	entity.LifeDeathCommitted:    {entity.LifeRespawnable},
	entity.LifeDeathVoided:       {entity.LifeRespawnable},
	entity.LifeRespawnable:       {entity.LifeAlive},
}

// Legal reports whether from → to is a transition of the contract.
func Legal(from, to entity.LifeState) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Lock takes a living entity whose HP reached zero into DYING_LOCKED at
// now: from here it is not alive, so it takes no damage, heal, move or
// skill. It reports false (and changes nothing) for an entity already
// dying or dead, so a second lethal hit in the same tick is no new death.
func Lock(e *entity.Entity, killer entity.ID, root uint64, now num.Millis) bool {
	if !e.Alive || e.Life != entity.LifeAlive {
		return false
	}
	e.Life, e.Alive = entity.LifeDyingLocked, false
	e.Death = entity.Death{At: now, Killer: killer, Root: root}
	return true
}

// Settle finishes a DYING_LOCKED death at now: DEATH_COMPUTED and
// DEATH_COMMITTED with nothing to compute or commit in P1, then
// RESPAWNABLE at once for a player (respawnable_at = now; there is no
// respawn delay in P1) with the display name key of its respawn point.
// Others stay DEATH_COMMITTED.
func Settle(e *entity.Entity, now num.Millis, pointKey string) error {
	path := []entity.LifeState{entity.LifeDeathComputed, entity.LifeDeathCommitted}
	if e.Kind == entity.Player {
		path = append(path, entity.LifeRespawnable)
	}
	for _, to := range path {
		if err := step(e, to); err != nil {
			return err
		}
	}
	if e.Kind == entity.Player {
		e.Death.RespawnableAt, e.Death.PointKey = now, pointKey
	}
	return nil
}

func step(e *entity.Entity, to entity.LifeState) error {
	if !Legal(e.Life, to) {
		return fmt.Errorf("%w: entity %d %d → %d", ErrIllegal, e.ID, e.Life, to)
	}
	e.Life = to
	return nil
}

// Respawn brings a RESPAWNABLE entity back to life with the restored share
// of its maximum HP and MP (hpMax, mpMax).
func Respawn(r Rules, e *entity.Entity, hpMax, mpMax int64) error {
	if err := step(e, entity.LifeAlive); err != nil {
		return err
	}
	e.Alive, e.Death = true, entity.Death{}
	e.Combat.HP, e.Combat.MP, e.Combat.MPCarry = attr.RestoreShare(hpMax, r.Restore), attr.RestoreShare(mpMax, r.Restore), 0
	outOfCombat(&e.Combat)
	return nil
}

// outOfCombat starts a respawned player out of combat (ISS-305②): no
// session, no latest combat event, so the out-of-combat recovery runs at
// once, and no recovery carried over from before the death. The session's
// combat.session.ended was published at the death.
func outOfCombat(c *entity.Combat) {
	c.State, c.LastCombat = entity.CombatState{}, 0
	c.HPCarry, c.HPRegenAcc, c.HPRegenOn = 0, 0, false
}

// Revive brings a dead entity of a private test range back with full HP
// and MP (P1-A19: a death there costs nothing): a DEATH_COMMITTED dummy
// passes RESPAWNABLE on the way, a player is RESPAWNABLE already.
func Revive(e *entity.Entity, hpMax, mpMax int64) error {
	if e.Life == entity.LifeDeathCommitted {
		if err := step(e, entity.LifeRespawnable); err != nil {
			return err
		}
	}
	if err := step(e, entity.LifeAlive); err != nil {
		return err
	}
	e.Alive, e.Death = true, entity.Death{}
	e.Combat.HP, e.Combat.MP, e.Combat.MPCarry = hpMax, mpMax, 0
	return nil
}
