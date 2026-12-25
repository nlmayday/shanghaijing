package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// openSpace is open ground with no safe zone (spawn.Space).
type openSpace struct{}

func (openSpace) Standable(geom.Pt) bool           { return true }
func (openSpace) NearSafeZone(geom.Pt, int64) bool { return false }

// bareBuilder makes bare living monsters (spawn.Builder).
type bareBuilder struct{}

func (bareBuilder) Monster(t spawn.Template, at geom.Pt) (entity.Entity, error) {
	return entity.Entity{Kind: entity.Monster, Template: t.ID, Alive: true, Profile: entity.Profile{Rank: t.Rank},
		Move: move.NewMover(at, 0, 0)}, nil
}

// bossFar is the region boss point, 300 m from the players (out of view).
var bossFar = geom.Pt{X: start + 300_000, Y: start}

// windowRig is a cast rig whose spawner runs one region boss pool far away.
func windowRig(t *testing.T) *castRig {
	t.Helper()
	p := spawn.Pool{ID: "qingqiu_region_boss", Monsters: []string{"m108"}, AliveLimit: 1, ReturnRadius: 49_000, Budget: 2,
		Circles: []mapdata.Circle{{ID: "sc_boss", Center: bossFar, Enabled: true}}}
	p.Window.Lo, p.Window.Hi = 2_100_000, 3_600_000
	sp, err := spawn.New(spawn.Config{Pools: []spawn.Pool{p}, Space: openSpace{}, Builder: bareBuilder{},
		Templates: map[string]spawn.Template{"m108": {ID: "m108", NameKey: "loc.monster.m108.name", Rank: "REGION_BOSS"}},
		Placement: spawn.Placement{Clearance: 1000, Attempts: 8}, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	return newCastRigOn(t, flat{}, cast.Config{}, scene.Config{MapID: "w01", Spawner: sp})
}

// windows are the RegionBossWindow events each connection received since
// the last call (all frames are dropped), and whether any connection saw
// an entity of template m108 enter its view.
func windows(r *castRig) (map[port.ConnID][]*pb.RegionBossWindow, bool) {
	out, seen := map[port.ConnID][]*pb.RegionBossWindow{}, false
	conns := r.fr.conns
	for i, env := range r.fr.take() {
		u := env.GetWorldTickUpdate()
		for _, ev := range u.GetEvents() {
			if w := ev.GetRegionBossWindow(); w != nil {
				out[conns[i]] = append(out[conns[i]], w)
			}
		}
		for _, a := range u.GetEntered() {
			seen = seen || a.GetTemplateId() == "m108"
		}
	}
	return out, seen
}

// P2-A11 (02_requirements/09 §6 item 5 妖王窗口公开，精确点位只在出现后显示):
// the whole map hears the region boss's window — alive when it spawns,
// respawning with death + 35..60 min when it dies — and so does a joining
// player's snapshot; nobody out of view learns where it stands.
func TestRegionBossWindowPublic(t *testing.T) {
	r := windowRig(t) // the rig's first tick spawned the boss (and dropped that tick's frames)
	snap := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_ENTER)
	if w := snap.GetRegionBossWindows(); len(w) != 1 || w[0].GetPoolId() != "qingqiu_region_boss" || w[0].GetMonsterTemplateId() != "m108" ||
		w[0].GetNameKey() != "loc.monster.m108.name" || w[0].GetState() != pb.RegionBossState_REGION_BOSS_STATE_ALIVE ||
		w[0].GetOpensAtUnixMs() != 0 || w[0].GetClosesAtUnixMs() != 0 {
		t.Fatalf("snapshot windows after the spawn %v", w)
	}
	for _, a := range snap.GetVisible() {
		if a.GetTemplateId() == "m108" {
			t.Fatal("the far boss is in the snapshot's view")
		}
	}
	r.tick()
	if got, _ := windows(r); len(got) != 0 {
		t.Fatalf("windows re-sent without a change: %v", got)
	}
	var boss *entity.Entity
	for _, e := range r.sc.Entities().All() {
		if e.Template == "m108" {
			boss = e
		}
	}
	boss.Alive = false
	died := r.at() + 50
	r.tick()
	got, seen := windows(r)
	if seen {
		t.Fatal("the far boss entered a view")
	}
	if len(got["c8"]) != 1 {
		t.Fatalf("c8 windows after the death %v", got["c8"])
	}
	if w := got["c9"]; len(w) != 1 || w[0].GetState() != pb.RegionBossState_REGION_BOSS_STATE_RESPAWNING ||
		w[0].GetOpensAtUnixMs() != int64(died)+2_100_000 || w[0].GetClosesAtUnixMs() != int64(died)+3_600_000 {
		t.Fatalf("windows after the death %v (died %d)", w, died)
	}
	snap = r.sc.Snapshot(r.peer, pb.SnapshotReason_SNAPSHOT_REASON_ENTER)
	if w := snap.GetRegionBossWindows(); len(w) != 1 || w[0].GetState() != pb.RegionBossState_REGION_BOSS_STATE_RESPAWNING {
		t.Fatalf("snapshot windows %v", w)
	}
}
