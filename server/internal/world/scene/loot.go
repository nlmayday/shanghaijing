package scene

import (
	"context"
	"log/slog"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Kill settlement in the loop (P2-A12a; world/loot/CONTRACT.md §5, §7):
// fights are recorded as hits land, a monster's death is booked in the
// death phase, frozen once the related characters' asset commands have
// results, planned on the loop and handed out through SettleKill. The
// outcome comes back through KillSettled.

// walletViews is the view a kill credit refreshes (spirit stone).
var walletViews = []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}

// HasLoot reports whether the scene settles kills.
func (s *Scene) HasLoot() bool { return s.cfg.Loot != nil }

// lootOnHit records a settlement's effective HP damage: a player's on a
// monster (effective first hit, 10 §7), a monster's on a player (tanking).
func (s *Scene) lootOnHit(t zone.Tick, atk, tgt *entity.Entity, hp int64) {
	if s.cfg.Loot == nil || atk == nil || tgt == nil || hp <= 0 {
		return
	}
	f := s.cfg.Loot.Fights()
	switch {
	case atk.Kind == entity.Player && tgt.Kind == entity.Monster:
		f.Damaged(uint64(tgt.ID), int64(atk.Character), 0, hp, int64(t.At), s.cfg.Loot.ReleaseOf(tgt.Template))
	case atk.Kind == entity.Monster && tgt.Kind == entity.Player:
		f.Tanked(uint64(atk.ID), int64(tgt.Character), hp, int64(t.At))
	}
}

// lootOnHeal records a player's effective heal on tgt: it keeps the
// ownerships the healer holds and counts as healing in every fight a
// healed player takes part in (10 §7; P2-A11). Overhealing is not
// effective and counts nothing.
func (s *Scene) lootOnHeal(t zone.Tick, src, tgt *entity.Entity, effective int64) {
	if s.cfg.Loot == nil || src == nil || src.Kind != entity.Player || effective <= 0 {
		return
	}
	var target int64
	if tgt != nil && tgt.Kind == entity.Player {
		target = int64(tgt.Character)
	}
	s.cfg.Loot.Fights().Healed(int64(src.Character), target, effective, int64(t.At))
}

// GaveUp implements ai.Host: a monster that gives up its fight and walks
// home (10 §4 leash reset) forgets its fight, so its effective first-hit
// ownership is cleared (10 §7; P2-A10).
func (s *Scene) GaveUp(e *entity.Entity) {
	if s.cfg.Loot != nil && e.Kind == entity.Monster {
		s.contributionReset(e) // P2-A11: the boss contribution is cleared too
		s.cfg.Loot.Fights().Forget(uint64(e.ID))
	}
	s.phantomsGone(e)
}

// lootOnMechanic records a player's mechanic action on a monster (a
// control that interrupted its windup): it keeps the player's ownership of
// it (10 §7 机制行为; P2-A10). Interrupting a heavy cast is the key
// mechanic (ISS-337②, 总指挥 2026-12-26): it sets the player's mechanic
// mark and counts in the mechanic part of any monster with a contribution
// ledger. A control that failed to interrupt never gets here.
func (s *Scene) lootOnMechanic(t zone.Tick, src, tgt *entity.Entity, heavy bool) {
	if s.cfg.Loot != nil && src != nil && tgt != nil && src.Kind == entity.Player && tgt.Kind == entity.Monster {
		_, ledger := s.cfg.Loot.ContributionOf(tgt.Template)
		s.cfg.Loot.Fights().Acted(uint64(tgt.ID), int64(src.Character), int64(t.At), heavy && ledger)
	}
}

// lootDied books a dead monster (death phase, before it leaves the map).
func (s *Scene) lootDied(t zone.Tick, e *entity.Entity) {
	if s.cfg.Loot == nil || e.Kind != entity.Monster || s.cfg.TestRange {
		return
	}
	s.contributionFinal(t, e)
	p := e.Move.Pos()
	s.cfg.Loot.Died(loot.Corpse{MonsterEntityID: uint64(e.ID), Template: e.Template, MapID: s.cfg.MapID,
		MapInstance: s.mapInstance(), Region: s.cfg.Region, Node: int(e.Attrs.Anchors().Node),
		PosXMM: int32(p.X), PosYMM: int32(p.Y), KilledAtUnixMs: int64(t.At), GMSpawned: e.GMSpawned})
}

func (s *Scene) mapInstance() string {
	if s.cfg.Sync.Instance != "" {
		return s.cfg.Sync.Instance
	}
	return s.cfg.MapID
}

// lootStep freezes and plans the deaths that are ready and submits every
// plan due (death phase).
func (s *Scene) lootStep(t zone.Tick) {
	if s.cfg.Loot == nil {
		return
	}
	plans, errs := s.cfg.Loot.Step(int64(t.At), lootEnv{s})
	for _, err := range errs {
		s.lootLog(slog.LevelError, "kill settlement not planned", slog.Any("error", err))
	}
	for _, p := range plans {
		s.groundPlanned(p)
		if s.cfg.SettleKill == nil {
			s.KillSettled(t, p.DeathEvent, lootplan.SettleResult{},
				port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "kill settlement not wired"))
			continue
		}
		s.cfg.SettleKill(p)
	}
}

// KillSettled takes a settlement outcome on the loop (the world calls it
// through the zone's command queue): committed — the draws' roll events go
// out, the recipients' wallets are refreshed and OnKillSettled runs;
// refused (*port.Error) — the planned drops are CANCELLED, never shown;
// anything else — the outcome is unknown and the same plan is resubmitted
// on the next death phase.
func (s *Scene) KillSettled(t zone.Tick, death lootplan.DeathEventID, res lootplan.SettleResult, err error) {
	if s.cfg.Loot == nil {
		return
	}
	st, done := s.cfg.Loot.Settled(death, res, err)
	if !done {
		if err != nil {
			s.lootLog(slog.LevelWarn, "kill settlement outcome unknown; resubmitting", slog.String("death_event_id", death.String()),
				slog.Any("error", err))
		}
		return
	}
	if !st.Committed() {
		s.lootLog(slog.LevelWarn, "kill settlement refused; drops cancelled", slog.String("death_event_id", death.String()),
			slog.String("code", st.Refused.Code.String()))
		s.groundCancelled(st.Plan)
		return
	}
	s.groundSettled(t, st)
	for _, ev := range loot.RollEvents(st, t.Seq, int64(t.At)) {
		_ = s.cfg.Telemetry.Emit(ev)
	}
	for _, g := range st.Plan.Grants {
		if g.SpiritStone > 0 && s.cfg.Assets != nil {
			s.cfg.Assets.Refresh(port.CharacterID(g.CharacterID), walletViews, st.Result.WalletOf(g.CharacterID)...)
		}
		if g.Cultivation > 0 {
			// What the entry committed, not the plan's grant: a boundary may
			// have cut part or all of it (P2-B09c).
			cr, ok := st.Result.CultivationOf(g.CharacterID)
			if !ok && st.Plan.Source.GMSpawned {
				continue // ISS-411②: a regular character gets nothing from a GM-spawned monster
			}
			s.growthReload(port.CharacterID(g.CharacterID), GrowthCause{Cultivation: cr.Amount, Capped: cr.Capped(),
				RootEventID: death.RootEvent(), SourceClass: pb.SourceClass_SOURCE_CLASS_NATURAL})
		}
	}
	s.questsAfterKill(st.Plan)
	s.tutorialAfterKill(st.Plan)
	if s.cfg.OnKillSettled != nil {
		s.cfg.OnKillSettled(t, st)
	}
}

func (s *Scene) lootLog(level slog.Level, msg string, attrs ...slog.Attr) {
	if s.cfg.Log == nil {
		return
	}
	attrs = append(attrs, slog.String("map_id", s.cfg.MapID))
	switch level {
	case slog.LevelError:
		s.cfg.Log.Error(context.Background(), msg, attrs...)
	default:
		s.cfg.Log.Warn(context.Background(), msg, attrs...)
	}
}

// lootEnv answers the book's questions about the map's characters.
type lootEnv struct{ s *Scene }

func (e lootEnv) Pending(c int64) bool {
	return e.s.cfg.Assets != nil && e.s.cfg.Assets.PendingCount(port.CharacterID(c)) > 0
}

// TestAccount is c's account test mark: its entity's while it is on the
// map, else remembered from when it left (ISS-285: the mark is the
// account's, not dependent on being on the map).
func (e lootEnv) TestAccount(c int64) bool {
	if p, ok := e.s.ents.ByCharacter(port.CharacterID(c)); ok {
		return p.Profile.TestAccount
	}
	_, left := e.s.leftTest[port.CharacterID(c)]
	return left
}

// rememberTestMark keeps a leaving test-account player's mark (ISS-285).
func (s *Scene) rememberTestMark(e *entity.Entity) {
	if e.Kind != entity.Player || !e.Profile.TestAccount {
		return
	}
	if s.leftTest == nil {
		s.leftTest = map[port.CharacterID]struct{}{}
	}
	s.leftTest[e.Character] = struct{}{}
}
