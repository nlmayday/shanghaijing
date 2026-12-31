package world

import (
	"context"
	"slices"
	"strconv"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// placeTemplateDummy places a dummy on m208 at 79 000/60 000 next to the
// invincible character (teleported outside the camp's safe zone).
func placeTemplateDummy(t *testing.T, h *harness, tpl string, fights, moves bool) (*pb.PlaceDummyResponse, error) {
	t.Helper()
	if _, err := await(h, func() (*pb.TeleportResponse, error) {
		return h.s.Teleport(context.Background(), gmA, &pb.TeleportRequest{Target: charTarget(char), Position: &pb.Vec2{XMm: 78_000, YMm: 60_000}})
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := await(h, func() (*pb.SetInvincibleResponse, error) {
		return h.s.SetInvincible(context.Background(), gmA, &pb.SetInvincibleRequest{Target: charTarget(char), Enabled: true})
	}); err != nil {
		t.Fatal(err)
	}
	return await(h, func() (*pb.PlaceDummyResponse, error) {
		return h.s.PlaceDummy(context.Background(), gmA, &pb.PlaceDummyRequest{MapInstanceId: "w01#1", Position: &pb.Vec2{XMm: 79_000, YMm: 60_000},
			HpMax: 6000, Defense: 0, FightsBack: fights, Moves: moves, TemplateId: tpl})
	})
}

// hitUntilBelow sets the dummy's HP to just above bps of its max and lands
// the character's basic attacks until the HP falls below it.
func hitUntilBelow(t *testing.T, h *harness, id uint64, bps int64, seq *uint32) {
	t.Helper()
	line := 6000 * bps / num.BPSScale
	h.onLoop(char, func(zone.Tick) {
		e, _ := h.s.instances["w01"].sc.Entities().Get(entity.ID(id))
		e.Combat.HP = line + 1
	})
	for range 10 {
		*seq++
		env := &pb.Envelope{RequestId: "t" + strconv.Itoa(int(*seq)), Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
			CastSeq: *seq, SkillId: "qmj_a0", TargetEntityId: id, Facing: &pb.Direction{}}}}
		if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
			t.Fatal(err)
		}
		h.steps(30)
		var hp int64
		h.onLoop(char, func(zone.Tick) {
			e, _ := h.s.instances["w01"].sc.Entities().Get(entity.ID(id))
			hp = e.Combat.HP
		})
		if hp < line {
			return
		}
	}
	t.Fatalf("HP never fell below %d bps of 6000", bps)
}

// Controller ruling 2026-12-31 ②: PlaceDummy with template_id m208 is that
// boss with the asked HP max and defense: m208's skills and phase table,
// phases at the configured proportions of the new HP max through real
// damage; GM-spawned, so DespawnEntity removes it. A draft template is
// GM_CONFIG_ID_UNKNOWN like SpawnMonster.
func TestGMPlaceTemplateDummy(t *testing.T) {
	h := newGMHarness(t)
	res, err := placeTemplateDummy(t, h, "m208", true, false)
	if err != nil {
		t.Fatal(err)
	}
	id := res.GetEntityId()
	want := h.s.deps.Runtime.tpls["m208"].Skills
	h.onLoop(char, func(zone.Tick) {
		e, ok := h.s.instances["w01"].sc.Entities().Get(entity.ID(id))
		if !ok {
			t.Fatal("template dummy not on the map")
		}
		hp, _ := e.Stats.Get(attr.StatHPMax)
		def, _ := e.Stats.Get(attr.StatDef)
		if e.Template != "m208" || e.Kind != entity.Monster || !slices.Equal(e.Mob.Skills, want) || len(want) == 0 {
			t.Fatalf("template dummy %v kind %v skills %v, want m208 skills %v", e.Template, e.Kind, e.Mob.Skills, want)
		}
		if hp != 6000 || e.Combat.HP != 6000 || def != 0 || !e.GMSpawned || e.GMDebug != "gm-a" {
			t.Errorf("template dummy HP %d/%d DEF %d gm %v %q", e.Combat.HP, hp, def, e.GMSpawned, e.GMDebug)
		}
	})
	h.dl.take("c1")
	var seq uint32
	hitUntilBelow(t, h, id, 7000, &seq)
	hitUntilBelow(t, h, id, 3500, &seq)
	h.steps(2)
	var phases []*pb.BossPhaseChanged
	for _, f := range h.dl.take("c1") {
		for _, ev := range f.GetWorldTickUpdate().GetEvents() {
			if p := ev.GetBossPhaseChanged(); p != nil && p.GetEntityId() == id {
				phases = append(phases, p)
			}
		}
	}
	if len(phases) != 2 || phases[0].GetPhaseIndex() != 2 || phases[0].GetHpThresholdBps() != 7000 ||
		phases[1].GetPhaseIndex() != 3 || phases[1].GetHpThresholdBps() != 3500 {
		t.Fatalf("phase events %+v, want 2 at 7000 and 3 at 3500", phases)
	}
	h.onLoop(char, func(zone.Tick) {
		e, _ := h.s.instances["w01"].sc.Entities().Get(entity.ID(id))
		if e.Mob.Phase != 3 || !slices.Equal(e.Mob.PhaseBPS, []uint32{7000, 3500}) {
			t.Errorf("phase %d thresholds %v", e.Mob.Phase, e.Mob.PhaseBPS)
		}
	})
	if got, err := h.despawn(id); err != nil || got.GetTemplateId() != "m208" {
		t.Fatalf("despawn %v %v", got, err)
	}
	if _, err := placeTemplateDummy(t, h, "m207", true, true); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN {
		t.Fatalf("draft m207: %v", err)
	}
}

// With a template, fights_back=false strips the skills and moves=false
// roots it (move speed 0); both true keep the template's skills and speed.
func TestGMTemplateDummyFlags(t *testing.T) {
	h := newGMHarness(t)
	tpl := h.s.deps.Runtime.tpls["m208"]
	for _, c := range []struct {
		fights, moves bool
	}{{true, true}, {false, true}, {true, false}, {false, false}} {
		res, err := placeTemplateDummy(t, h, "m208", c.fights, c.moves)
		if err != nil {
			t.Fatal(err)
		}
		h.onLoop(char, func(zone.Tick) {
			e, _ := h.s.instances["w01"].sc.Entities().Get(entity.ID(res.GetEntityId()))
			speed, _ := e.Stats.Get(attr.StatMoveSpeed)
			if c.fights != (len(e.Mob.Skills) == len(tpl.Skills)) || (!c.fights && len(e.Mob.Skills) != 0) {
				t.Errorf("fights %v: skills %v", c.fights, e.Mob.Skills)
			}
			if c.moves != (speed == tpl.MoveSpeed) || (!c.moves && speed != 0) {
				t.Errorf("moves %v: speed %d", c.moves, speed)
			}
		})
		if _, err := h.despawn(res.GetEntityId()); err != nil {
			t.Fatal(err)
		}
	}
}
