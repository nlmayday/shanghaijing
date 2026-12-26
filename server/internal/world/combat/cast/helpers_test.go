package cast_test

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

var formal struct {
	once sync.Once
	book *cast.Book
	snap bind.Source
	b    bind.Bundle
	kit  bind.TimelineKit
	err  error
}

func book(t testing.TB) *cast.Book {
	t.Helper()
	formal.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			formal.err = err
			return
		}
		snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))}).Load(filepath.Join(data, "config"))
		if err != nil {
			formal.err = err
			return
		}
		b := bind.Bind(snap)
		kit, _, err := bind.Timeline(snap, b)
		if err != nil {
			formal.err = err
			return
		}
		formal.snap, formal.b, formal.kit = snap, b, kit
		formal.book, formal.err = cast.NewBook(snap, b, kit)
	})
	if formal.err != nil {
		t.Fatal(formal.err)
	}
	return formal.book
}

// world is a test World over a fixed entity list.
type world struct {
	ents   map[entity.ID]*entity.Entity
	rng    bool
	stacks int
	walls  []geom.Seg // map blockers for sight lines
}

func (w *world) Entity(id entity.ID) (*entity.Entity, bool) {
	e, ok := w.ents[id]
	return e, ok
}
func (w *world) TestRange() bool                                   { return w.rng }
func (w *world) Stacks(owner, holder *entity.Entity, s string) int { return w.stacks }
func (w *world) All() []*entity.Entity {
	return []*entity.Entity{w.ents[casterID], w.ents[dummyID]}
}
func (w *world) InSafeZone(geom.Pt) bool { return false }
func (w *world) SightBlocked(a, b geom.Pt) bool {
	return geom.SightBlocked(a, b, w.walls)
}

const (
	casterID = entity.ID(1)
	dummyID  = entity.ID(2)
)

// rig is a swordsman (qmj, manual qmj_sha) at node with full 90 MP and a
// dummy 2 m east of it.
func rig(t testing.TB, node build.Node, bar ...build.SkillID) (*world, *entity.Entity, *entity.Entity) {
	t.Helper()
	c := &entity.Entity{ID: casterID, Kind: entity.Player, Character: 7, Alive: true,
		Move:   move.NewMover(geom.Pt{X: 10_000, Y: 10_000}, 0, 0),
		Skills: entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: node, Basic: "qmj_a0", Bar: bar}}
	set(c, attr.StatMPMax, 90)
	c.Combat.MP = 90
	d := &entity.Entity{ID: dummyID, Kind: entity.Dummy, Alive: true, Move: move.NewMover(geom.Pt{X: 12_000, Y: 10_000}, 0, 0)}
	set(d, attr.StatHPMax, 1_000_000)
	d.Combat.HP = 1_000_000
	return &world{ents: map[entity.ID]*entity.Entity{casterID: c, dummyID: d}}, c, d
}

func set(e *entity.Entity, id attr.StatID, v int64) {
	i, _ := id.Index()
	e.Stats.Values[i] = v
}
