package scene_test

import (
	"strconv"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-F04 二段释放 (乘风返影 wly_f2, ISS-353; 02_requirements/04 §8.2
// WLY-F2): the first stage records the caster's position and opens a
// recast window as long as its return point effect's duration_ms; the
// same skill pressed again inside the window is the second stage and
// returns the caster there. The cooldown starts when the window ends: at
// the second stage or at the window's expiry, whichever comes first
// (总指挥 2026-12-26). Hard control forbids the return; beyond the return
// distance or with the point unreachable the return fails and the cooldown
// still runs. Every number below is read from the book (data/config).

const recastSkill = "wly_f2"

// recastNumbers are wly_f2's configured window, cooldown, cost and return
// distance.
type recastNumbers struct {
	window, cooldown num.Millis
	cost             int64
	reach            int64
}

func recastConfig(t *testing.T) recastNumbers {
	t.Helper()
	bk, _, _ := combatKit(t)
	en, ok := bk.Entry(build.SkillID(recastSkill))
	if !ok || en.Display.GetRecast() == nil {
		t.Fatalf("%s: no recast display", recastSkill)
	}
	return recastNumbers{window: num.Millis(en.Display.GetRecast().GetWindowMs()), cooldown: en.Contract.Cooldown,
		cost: en.Contract.Cost, reach: int64(en.Contract.Range)}
}

// recastRig is a control rig on terr with a 御风 caster at node 5 and
// 乘风返影 on the bar.
func recastRig(t *testing.T, terr move.Terrain) *castRig {
	t.Helper()
	r := ccRig(t, terr)
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "wly", Manual: "wly_feng", Node: 5, Basic: "wly_a0",
		Bar: []build.SkillID{recastSkill}})
	r.tick()
	r.fr.take()
	return r
}

// recastTick is what one tick sent the caster about the recast skill.
type recastTick struct {
	at        num.Millis
	windows   []*pb.SkillRecastWindow
	cooldowns []*pb.CooldownEntry
	err       pb.ErrorCode
	resolved  bool
}

// step runs one tick with cmds and returns what the caster (c9) got.
func (r *castRig) recastStep(cmds ...*pb.Envelope) recastTick {
	r.tick(cmds...)
	out := recastTick{at: r.at()}
	for _, env := range r.fr.takeFor("c9") {
		if e := env.GetError(); e != nil {
			out.err = e.Code
		}
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if w := ev.GetSkillRecastWindow(); w != nil && w.SkillId == recastSkill {
				out.windows = append(out.windows, w)
			}
			for _, c := range ev.GetCooldownSync().GetCooldowns() {
				if c.SkillId == recastSkill {
					out.cooldowns = append(out.cooldowns, c)
				}
			}
			if x := ev.GetSkillResolved(); x != nil && x.SkillId == recastSkill {
				out.resolved = true
			}
		}
	}
	return out
}

// stage1 casts the first stage and runs to its commit: it returns the tick
// that opened the window. No cooldown may reach the client on the way.
func stage1(t *testing.T, r *castRig) recastTick {
	t.Helper()
	tk := r.recastStep(r.submit(recastSkill, 0))
	for range 20 {
		if tk.err != 0 {
			t.Fatalf("stage 1 refused: %s", tk.err)
		}
		if len(tk.cooldowns) > 0 {
			t.Fatalf("stage 1 sent a cooldown %v before its window ended", tk.cooldowns)
		}
		if len(tk.windows) > 0 {
			return tk
		}
		tk = r.recastStep()
	}
	t.Fatal("stage 1 opened no recast window")
	return recastTick{}
}

// stage2 submits the second stage and runs it to its end; it returns the
// submission tick and whether the cast resolved.
func stage2(t *testing.T, r *castRig) recastTick {
	t.Helper()
	tk := r.recastStep(r.submit(recastSkill, 0))
	if tk.err != 0 {
		t.Fatalf("stage 2 refused: %s", tk.err)
	}
	for i := 0; i < 20 && !tk.resolved; i++ {
		tk.resolved = r.recastStep().resolved
	}
	if !tk.resolved {
		t.Fatal("stage 2 did not resolve")
	}
	return tk
}

func (r *castRig) recastWindows() []*pb.SkillRecastWindow {
	return r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME).GetSelf().GetRecastWindows()
}

// The first stage spends its cost at the commit, opens the window at the
// commit's time plus window_ms (SkillRecastWindow to the caster, and in
// SelfState.recast_windows) and starts no cooldown.
func TestRecastStage1OpensWindow(t *testing.T) {
	n := recastConfig(t)
	r := recastRig(t, flat{})
	mp := r.pl.Combat.MP
	tk := stage1(t, r)
	if len(tk.windows) != 1 || tk.windows[0].ExpiresAtUnixMs != int64(tk.at+n.window) {
		t.Fatalf("window events %v at %d, want one expiring at %d", tk.windows, tk.at, tk.at+n.window)
	}
	if got := r.pl.Combat.MP; got != mp-n.cost {
		t.Errorf("mp %d after stage 1, want %d", got, mp-n.cost)
	}
	if cd, ok := r.pl.Combat.CooldownOf(recastSkill); ok && cd.ReadyAt > tk.at {
		t.Errorf("cooldown %+v started at stage 1", cd)
	}
	ws := r.recastWindows()
	if len(ws) != 1 || ws[0].SkillId != recastSkill || ws[0].ExpiresAtUnixMs != int64(tk.at+n.window) {
		t.Errorf("SelfState.recast_windows %v", ws)
	}
	// A periodic save during the window keeps the latest cooldown the
	// window can end in, so a crash never resets the skill.
	saved := false
	for _, cd := range r.sc.StateOf(r.pl, tk.at).Cooldowns {
		saved = saved || cd.Key == recastSkill && cd.ExpiresUnixMs == int64(tk.at+n.window+n.cooldown)
	}
	if !saved {
		t.Errorf("saved state has no cooldown of %s ending at %d", recastSkill, tk.at+n.window+n.cooldown)
	}
}

// The second stage inside the window returns the caster to the recorded
// position, costs nothing more, closes the window (expires 0) and starts
// the full cooldown at the second stage's submission.
func TestRecastStage2Returns(t *testing.T) {
	n := recastConfig(t)
	r := recastRig(t, flat{})
	home := r.pl.Move.Pos()
	stage1(t, r)
	r.sc.Place(r.pl, geom.Pt{X: home.X + n.reach/2, Y: home.Y})
	r.recastStep()
	mp := r.pl.Combat.MP
	tk := stage2(t, r)
	if len(tk.windows) != 1 || tk.windows[0].ExpiresAtUnixMs != 0 {
		t.Fatalf("window events at stage 2 %v, want one close", tk.windows)
	}
	if len(tk.cooldowns) != 1 || tk.cooldowns[0].ReadyAtUnixMs != int64(tk.at+n.cooldown) ||
		tk.cooldowns[0].TotalMs != uint32(n.cooldown) {
		t.Fatalf("cooldown at stage 2 %v, want ready at %d total %d", tk.cooldowns, tk.at+n.cooldown, n.cooldown)
	}
	if got := r.pl.Move.Pos(); got != home {
		t.Errorf("returned to %v, want %v", got, home)
	}
	if got := r.pl.Combat.MP; got != mp {
		t.Errorf("stage 2 spent mp: %d → %d", mp, got)
	}
	if ws := r.recastWindows(); len(ws) != 0 {
		t.Errorf("window still listed after stage 2: %v", ws)
	}
	if tk := r.recastStep(r.submit(recastSkill, 0)); tk.err != pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN {
		t.Errorf("third press answered %s, want SKILL_ON_COOLDOWN", tk.err)
	}
}

// Without a second stage the window expires at its absolute time: that
// tick closes it and the cooldown runs from the expiry.
func TestRecastWindowExpires(t *testing.T) {
	n := recastConfig(t)
	r := recastRig(t, flat{})
	opened := stage1(t, r)
	expires := opened.at + n.window
	var closed recastTick
	for r.at() < expires+200 {
		tk := r.recastStep()
		if len(tk.windows) > 0 {
			closed = tk
			break
		}
	}
	if len(closed.windows) != 1 || closed.windows[0].ExpiresAtUnixMs != 0 || closed.at != expires {
		t.Fatalf("close %v at %d, want one close at %d", closed.windows, closed.at, expires)
	}
	if len(closed.cooldowns) != 1 || closed.cooldowns[0].ReadyAtUnixMs != int64(expires+n.cooldown) ||
		closed.cooldowns[0].TotalMs != uint32(n.cooldown) {
		t.Fatalf("cooldown at expiry %v, want ready at %d", closed.cooldowns, expires+n.cooldown)
	}
	if tk := r.recastStep(r.submit(recastSkill, 0)); tk.err != pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN {
		t.Errorf("press after expiry answered %s, want SKILL_ON_COOLDOWN", tk.err)
	}
}

// pitAt makes one point unstandable once armed (the recorded point turned
// unreachable after the first stage).
type pitAt struct {
	flat
	p     geom.Pt
	armed *bool
}

func (t pitAt) Standable(p geom.Pt) bool { return !*t.armed || p != t.p }

// recastWall blocks every segment crossing x once armed.
type recastWall struct {
	flat
	x     int64
	armed *bool
}

func (t recastWall) SegmentBlocked(a, b geom.Pt) bool {
	return *t.armed && min(a.X, b.X) < t.x && max(a.X, b.X) > t.x
}

// Beyond the return distance, or with the point unreachable (not
// standable, a wall between), the second stage still casts but the return
// fails: the caster stays, the window closes and the cooldown runs.
func TestRecastReturnFails(t *testing.T) {
	n := recastConfig(t)
	home := geom.Pt{X: start, Y: start}
	cases := []struct {
		name string
		terr func(armed *bool) move.Terrain
		away int64
	}{
		{"beyond the return distance", func(*bool) move.Terrain { return flat{} }, n.reach + 1000},
		{"point not standable", func(a *bool) move.Terrain { return pitAt{p: home, armed: a} }, n.reach / 2},
		{"wall between", func(a *bool) move.Terrain { return recastWall{x: home.X + n.reach/4, armed: a} }, n.reach / 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			armed := false
			r := recastRig(t, tc.terr(&armed))
			stage1(t, r)
			away := geom.Pt{X: home.X + tc.away, Y: home.Y}
			r.sc.Place(r.pl, away)
			armed = true
			tk := stage2(t, r)
			if got := r.pl.Move.Pos(); got != away {
				t.Errorf("moved to %v, want to stay at %v", got, away)
			}
			if len(tk.windows) != 1 || tk.windows[0].ExpiresAtUnixMs != 0 {
				t.Errorf("window events %v, want one close", tk.windows)
			}
			if len(tk.cooldowns) != 1 || tk.cooldowns[0].ReadyAtUnixMs != int64(tk.at+n.cooldown) {
				t.Errorf("cooldown %v, want ready at %d", tk.cooldowns, tk.at+n.cooldown)
			}
		})
	}
}

// Hard control forbids the second stage (SKILL_ACTION_LOCKED); the window
// stays open and its expiry still starts the cooldown.
func TestRecastHardControlRefused(t *testing.T) {
	n := recastConfig(t)
	r := recastRig(t, flat{})
	opened := stage1(t, r)
	r.applyInTick(t, r.dummy, r.pl, "t_stun")
	r.fr.take()
	tk := r.recastStep(r.submit(recastSkill, 0))
	if tk.err != pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED || len(tk.windows) != 0 {
		t.Fatalf("stunned second stage: code %s, window events %v", tk.err, tk.windows)
	}
	if ws := r.recastWindows(); len(ws) != 1 {
		t.Fatalf("window gone under control: %v", ws)
	}
	expires := opened.at + n.window
	for r.at() < expires {
		r.recastStep()
	}
	cd, ok := r.pl.Combat.CooldownOf(recastSkill)
	if !ok || cd.ReadyAt != expires+n.cooldown {
		t.Errorf("cooldown %+v, want ready at %d", cd, expires+n.cooldown)
	}
}

// Leaving the map ends the window (跨地图返回失败): the exported state
// carries the cooldown started at the leave.
func TestRecastLeaveStartsCooldown(t *testing.T) {
	n := recastConfig(t)
	r := recastRig(t, flat{})
	stage1(t, r)
	r.n++
	at := r.at()
	st, ok := r.sc.Leave(zone.Tick{Seq: r.n, At: at}, 9, "c9", false)
	if !ok {
		t.Fatal("leave refused")
	}
	for _, cd := range st.Cooldowns {
		if cd.Key == recastSkill {
			if cd.ExpiresUnixMs != int64(at+n.cooldown) {
				t.Fatalf("exported cooldown ready at %d, want %d", cd.ExpiresUnixMs, at+n.cooldown)
			}
			return
		}
	}
	t.Fatalf("no exported cooldown of %s in %+v", recastSkill, st.Cooldowns)
}

// Client message contract (P2-C12 fields, ISS-353): for stage 1 → stage 2
// the caster receives, in order, exactly SkillRecastWindow{expires}, then
// at stage 2 SkillRecastWindow{0} with CooldownSync{ready, total} in the
// same tick; onlookers receive no SkillRecastWindow.
func TestRecastClientMessages(t *testing.T) {
	n := recastConfig(t)
	r := recastRig(t, flat{})
	var seq []string
	peerSaw := false
	record := func(cmds ...*pb.Envelope) num.Millis {
		r.tick(cmds...)
		for i, env := range r.fr.list {
			for _, ev := range env.GetWorldTickUpdate().GetEvents() {
				w := ev.GetSkillRecastWindow()
				if r.fr.conns[i] != "c9" {
					peerSaw = peerSaw || w != nil
					continue
				}
				if w != nil {
					seq = append(seq, "window:"+itoa(w.ExpiresAtUnixMs))
				}
				for _, c := range ev.GetCooldownSync().GetCooldowns() {
					if c.SkillId == recastSkill {
						seq = append(seq, "cooldown:"+itoa(c.ReadyAtUnixMs)+"/"+itoa(int64(c.TotalMs)))
					}
				}
			}
		}
		r.fr.take()
		return r.at()
	}
	record(r.submit(recastSkill, 0))
	var opened num.Millis
	for range 20 {
		if len(seq) > 0 {
			break
		}
		opened = record()
	}
	for range 10 {
		record()
	}
	second := record(r.submit(recastSkill, 0))
	for range 10 {
		record()
	}
	want := []string{"window:" + itoa(int64(opened+n.window)), "window:0",
		"cooldown:" + itoa(int64(second+n.cooldown)) + "/" + itoa(int64(n.cooldown))}
	if len(seq) != len(want) {
		t.Fatalf("caster messages %v, want %v", seq, want)
	}
	for i := range want {
		if seq[i] != want[i] {
			t.Fatalf("caster messages %v, want %v", seq, want)
		}
	}
	if peerSaw {
		t.Error("an onlooker received SkillRecastWindow")
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// Death closes the window at once (总指挥 2026-12-27, ISS-353④), like
// leaving the map: in the death tick the caster gets SkillRecastWindow{0}
// and the CooldownSync of the cooldown that starts at the death; the
// snapshot holds no window afterwards.
func TestRecastDeathClosesWindow(t *testing.T) {
	n := recastConfig(t)
	r := newDeathRig(t, farSpot, nearSpot)
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "wly", Manual: "wly_feng", Node: 5, Basic: "wly_a0",
		Bar: []build.SkillID{recastSkill}})
	r.tick()
	r.fr.take()
	stage1(t, r)
	r.pl.Combat.HP = 50
	if r.sc.Cast(r.dummy, "n01_bite", r.pl.ID) != 0 {
		t.Fatal("dummy could not bite")
	}
	for range 8 {
		tk := r.recastStep()
		if len(tk.windows) == 0 {
			continue
		}
		if tk.windows[0].ExpiresAtUnixMs != 0 {
			t.Fatalf("death tick window %v, want expires 0", tk.windows[0])
		}
		if len(tk.cooldowns) != 1 || tk.cooldowns[0].ReadyAtUnixMs != int64(tk.at+n.cooldown) {
			t.Fatalf("death tick cooldowns %v, want one ready at %d", tk.cooldowns, tk.at+n.cooldown)
		}
		if w := r.recastWindows(); len(w) != 0 {
			t.Fatalf("snapshot still holds windows %v after death", w)
		}
		return
	}
	t.Fatal("the window stayed open after the caster died")
}
