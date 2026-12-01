package scene_test

import (
	"math"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
)

// trainingSpotFrames runs a player auto attacking in a crowd of n monsters
// for ticks ticks: every monster walks and turns, and the monsters in reach
// bite the player on their attack interval (the dev training spot with 30
// monsters, DEC-2026-148③). It returns the largest encoded frame of the
// two players and whether any frame had its moves cut.
func trainingSpotFrames(t *testing.T, budget, n, ticks, stagger int) (largest int, truncated bool) {
	t.Helper()
	_, b, _ := combatKit(t)
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", Resolver: res, InputBuffer: testBuffer,
		Sync: wsync.Config{BudgetBytes: budget}})
	speed, _ := attr.StatMoveSpeed.Index()
	var mobs []*entity.Entity
	for i := range n {
		// A ring 1.5 m around the player: every monster is in bite reach.
		ang := float64(i) * 2 * math.Pi / float64(n)
		at := geom.Pt{X: start + int64(1500*math.Cos(ang)), Y: start + int64(1500*math.Sin(ang))}
		m, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Monster, Template: "m101", Alive: true,
			Profile: entity.Profile{Name: "m101", Rank: "NORMAL_MELEE"}, Move: move.NewMover(at, 0, 0)})
		if err != nil {
			t.Fatal(err)
		}
		m.Stats.Values[speed] = 3000
		setStat(m, attr.StatHPMax, 1_000_000)
		setStat(m, attr.StatAtkMin, 10)
		setStat(m, attr.StatAtkMax, 10)
		m.Combat.HP, m.Combat.Interval = 1_000_000, 1600
		mobs = append(mobs, m)
	}
	r.tick(autoAttack(mobs[0].ID, true))
	r.fr.take()
	moved := 0
	for k := range ticks {
		for i, m := range mobs {
			// Half the crowd mills about (turning every half second), the
			// other half joins the fight one tick apart and then bites on
			// its attack interval (a biting monster stands still).
			if i%2 == 0 && (k+i)%10 == 0 {
				m.Move.Direction(uint32(k+1), uint32((k*90+i*61)%360)*1000, m.Lock())
			}
			if i%2 == 1 && k >= i*stagger {
				r.sc.Cast(m, "n01_bite", r.pl.ID)
			}
		}
		r.tick()
		for _, u := range updates(r.fr.take()) {
			largest = max(largest, proto.Size(u))
			truncated = truncated || u.MovesTruncated
			moved = max(moved, len(u.Moves))
		}
	}
	if moved < n/2 {
		t.Fatalf("at most %d moves in a frame: the crowd did not move", moved)
	}
	return largest, truncated
}

// The dev environment's downlink budget carries a training spot of 30
// monsters without cutting moves (DEC-2026-148③); the formal placeholder
// does not.
func TestDevDownlinkBudgetCarriesThirtyMonsters(t *testing.T) {
	combatKit(t)
	rt, err := bind.BindWorldRuntime(formalCombat.snap)
	if err != nil {
		t.Fatal(err)
	}
	// Staggered: the monsters join one tick apart; synchronised: the biters
	// all strike in the same tick (the worst burst of events).
	for _, stagger := range []int{1, 0} {
		need, _ := trainingSpotFrames(t, 1<<20, 30, 200, stagger)
		largest, cut := trainingSpotFrames(t, int(rt.DevDownlinkTickBudgetBytes), 30, 200, stagger)
		t.Logf("30 monsters, stagger %d: uncut frames up to %d bytes; dev budget %d bytes (largest frame %d)",
			stagger, need, rt.DevDownlinkTickBudgetBytes, largest)
		if cut {
			t.Errorf("stagger %d: dev budget %d bytes cut moves; uncut frames need up to %d bytes", stagger, rt.DevDownlinkTickBudgetBytes, need)
		}
	}
}
