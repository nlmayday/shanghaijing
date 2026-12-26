package spawn

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// Factory builds monsters and training dummies from configuration: the
// monster model of P1-A08 at the template's node and rank, the template's
// move speed and rank on the entity.
type Factory struct {
	Matrix matrix.Params // bind.Matrix
	Realm  realm.Params  // bind.Bundle.Realm
	// DummyNode is the realm node training dummies stand at (the initial
	// node, as GM still dummies, P1-A13).
	DummyNode build.Node
}

var (
	_ Builder      = Factory{}
	_ DummyBuilder = Factory{}
)

// trainingDummyID is the template ID of dev training spot dummies.
const trainingDummyID = "training_dummy"

// TrainingDummy implements DummyBuilder: a still dummy at DummyNode.
func (f Factory) TrainingDummy(at geom.Pt, hp int64) (entity.Entity, error) {
	return f.Dummy(trainingDummyID, at, f.DummyNode, hp)
}

// Monster implements Builder: a living monster at full HP.
func (f Factory) Monster(t Template, at geom.Pt) (entity.Entity, error) {
	an, err := realm.Anchors(f.Realm, t.Node)
	if err != nil {
		return entity.Entity{}, fmt.Errorf("spawn: %s: %w", t.ID, err)
	}
	base, interval, err := attrs.Monster(f.Matrix, t.Rank, an)
	if err != nil {
		return entity.Entity{}, fmt.Errorf("spawn: %s: %w", t.ID, err)
	}
	if t.HPOverride > 0 {
		hp, err := t.HPOverride.Apply(an.Attack, num.HalfUp)
		if err != nil {
			return entity.Entity{}, fmt.Errorf("spawn: %s: hp_fp_override: %w", t.ID, err)
		}
		setStat(&base, attr.StatHPMax, hp)
	}
	setStat(&base, attr.StatMoveSpeed, t.MoveSpeed)
	e := entity.Entity{Kind: entity.Monster, Template: t.ID, Alive: true,
		Profile: entity.Profile{Name: t.NameKey, Rank: t.Rank, ArtID: t.ArtID}, Move: move.NewMover(at, 0, 0),
		Mob: entity.Mob{Aggro: t.Aggro, Leash: t.Leash, Skills: t.Skills}}
	e.Attrs.SetAnchors(an)
	e.Attrs.SetBase(base)
	e.Stats = base
	e.Combat.Interval = interval
	attrs.Fill(&e)
	return e, nil
}

// Dummy builds a training dummy for the GM test range (P1-A19): it does
// not move or strike back (no move speed, no skills, no AI) and its HP is
// set; its defense anchor is the node's, so hits settle like on anything
// else at that node.
func (f Factory) Dummy(id string, at geom.Pt, node build.Node, hp int64) (entity.Entity, error) {
	if hp <= 0 {
		return entity.Entity{}, fmt.Errorf("%w: dummy HP %d", ErrConfig, hp)
	}
	an, err := realm.Anchors(f.Realm, node)
	if err != nil {
		return entity.Entity{}, fmt.Errorf("spawn: dummy: %w", err)
	}
	var base attr.Snapshot
	base.Layer = attr.LayerCombat
	setStat(&base, attr.StatHPMax, hp)
	e := entity.Entity{Kind: entity.Dummy, Template: id, Alive: true, Move: move.NewMover(at, 0, 0)}
	e.Attrs.SetAnchors(an)
	e.Attrs.SetBase(base)
	e.Stats = base
	attrs.Fill(&e)
	return e, nil
}

func setStat(s *attr.Snapshot, id attr.StatID, v int64) {
	i, _ := id.Index()
	s.Values[i] = v
}
