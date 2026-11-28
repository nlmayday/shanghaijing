// Package bind turns a configuration snapshot into the Params of the ten
// formula packages (P0-D11 交付 server/internal/gamedata/bind; data/README.md
// §6, §8). Each package binds on its own: a missing table fails only the
// packages that need it, and the error names the table and the task that
// enters its data. The workbench (P0-D15) and shj-sim share these bindings.
package bind

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// Source is the part of a snapshot the binders read; *gamedata.Snapshot
// implements it.
type Source interface {
	Hash() string
	Tables() []string
	ActiveRows(table string) []map[string]any
	ParamSet(id string) (gamedata.ParamSet, bool)
}

// Package names one formula package under server/internal/rules.
type Package string

// The ten formula packages, in the order of docs/tasks/P0/README.md.
const (
	Attr   Package = "attr"
	Combat Package = "combat"
	Skill  Package = "skill"
	Loot   Package = "loot"
	PK     Package = "pk"
	Realm  Package = "realm"
	Item   Package = "item"
	Forge  Package = "forge"
	Soul   Package = "soul"
	Econ   Package = "econ"
)

// Packages lists the ten formula packages.
func Packages() []Package {
	return []Package{Attr, Combat, Skill, Loot, PK, Realm, Item, Forge, Soul, Econ}
}

// Bound is one package's binding: its Params, or why it could not bind.
type Bound[T any] struct {
	Params T
	Err    error
}

// OK reports whether the package bound.
func (b Bound[T]) OK() bool { return b.Err == nil }

// Bundle is every package's binding against one snapshot.
type Bundle struct {
	ConfigHash string
	Attr       Bound[attr.Params]
	Combat     Bound[combat.Params]
	Skill      Bound[skill.Params]
	Loot       Bound[loot.Params]
	PK         Bound[pk.Params]
	Realm      Bound[realm.Params]
	Item       Bound[item.Params]
	Forge      Bound[forge.Params]
	Soul       Bound[soul.Params]
	Econ       Bound[econ.Params]
	// SkillExceptions is the skill budget exception register.
	SkillExceptions []skill.BudgetException
	// Gaps lists, per package, parameters the configuration has no field
	// or value for yet; the binding leaves them neutral and names them here
	// so reports and the workbench can show them.
	Gaps map[Package][]string
}

// Err is the binding error of p, nil when it bound.
func (b Bundle) Err(p Package) error {
	switch p {
	case Attr:
		return b.Attr.Err
	case Combat:
		return b.Combat.Err
	case Skill:
		return b.Skill.Err
	case Loot:
		return b.Loot.Err
	case PK:
		return b.PK.Err
	case Realm:
		return b.Realm.Err
	case Item:
		return b.Item.Err
	case Forge:
		return b.Forge.Err
	case Soul:
		return b.Soul.Err
	case Econ:
		return b.Econ.Err
	}
	return fmt.Errorf("bind: unknown package %q", p)
}

// FormulaVersion is the bound package's formula version ("" when unbound).
func (b Bundle) FormulaVersion(p Package) string {
	switch p {
	case Attr:
		return b.Attr.Params.FormulaVersion
	case Combat:
		return b.Combat.Params.FormulaVersion
	case Skill:
		return b.Skill.Params.FormulaVersion
	case Loot:
		return b.Loot.Params.FormulaVersion
	case PK:
		return b.PK.Params.FormulaVersion
	case Realm:
		return b.Realm.Params.FormulaVersion
	case Item:
		return b.Item.Params.FormulaVersion
	case Forge:
		return b.Forge.Params.FormulaVersion
	case Soul:
		return b.Soul.Params.FormulaVersion
	case Econ:
		return b.Econ.Params.FormulaVersion
	}
	return ""
}

// MissingTableError: a table a package needs is not in the snapshot.
type MissingTableError struct {
	Package Package
	Table   string
	// Task is the data-entry task that adds the table (data/README.md §8).
	Task string
}

func (e *MissingTableError) Error() string {
	return fmt.Sprintf("bind %s: missing table %s (entered by %s)", e.Package, e.Table, e.Task)
}

// ErrNotBound: every table is present but the field mapping for the package
// is not written yet; it is added as the data lands (P0-D11).
var ErrNotBound = errors.New("bind: field mapping not implemented yet")

// NotBoundError wraps ErrNotBound with the package name.
type NotBoundError struct{ Package Package }

func (e *NotBoundError) Error() string { return fmt.Sprintf("bind %s: %v", e.Package, ErrNotBound) }

// Unwrap returns ErrNotBound.
func (e *NotBoundError) Unwrap() error { return ErrNotBound }

// Bind binds every package against src.
func Bind(src Source) Bundle {
	have := map[string]bool{}
	for _, t := range src.Tables() {
		have[t] = true
	}
	b := Bundle{ConfigHash: src.Hash(), Gaps: map[Package][]string{}}
	b.Attr = bindOne(src, have, &b, Attr, binders.attr)
	b.Combat = bindOne(src, have, &b, Combat, binders.combat)
	b.Skill = bindOne(src, have, &b, Skill, binders.skill)
	b.Loot = bindOne(src, have, &b, Loot, binders.loot)
	b.PK = bindOne(src, have, &b, PK, binders.pk)
	b.Realm = bindOne(src, have, &b, Realm, binders.realm)
	b.Item = bindOne(src, have, &b, Item, binders.item)
	b.Forge = bindOne(src, have, &b, Forge, binders.forge)
	b.Soul = bindOne(src, have, &b, Soul, binders.soul)
	b.Econ = bindOne(src, have, &b, Econ, binders.econ)
	if b.Skill.OK() {
		b.SkillExceptions = skillExceptions(src)
	}
	return b
}

// validator is satisfied by every formula package's Params.
type validator interface{ Validate() error }

// bctx is what a binder reads from and where it records gaps.
type bctx struct {
	src  Source
	gaps []string
}

// gap records a parameter the configuration does not carry yet.
func (c *bctx) gap(format string, args ...any) { c.gaps = append(c.gaps, fmt.Sprintf(format, args...)) }

func bindOne[T validator](src Source, have map[string]bool, b *Bundle, p Package, fn func(*bctx) (T, error)) Bound[T] {
	for _, rt := range RequiredTables(p) {
		if !have[rt.Table] {
			return Bound[T]{Err: &MissingTableError{Package: p, Table: rt.Table, Task: rt.Task}}
		}
	}
	if fn == nil {
		return Bound[T]{Err: &NotBoundError{Package: p}}
	}
	c := &bctx{src: src}
	params, err := fn(c)
	if len(c.gaps) > 0 {
		b.Gaps[p] = c.gaps
	}
	if err != nil {
		return Bound[T]{Err: fmt.Errorf("bind %s: %w", p, err)}
	}
	if err := params.Validate(); err != nil {
		return Bound[T]{Err: fmt.Errorf("bind %s: validate: %w", p, err)}
	}
	return Bound[T]{Params: params}
}

// binderSet holds the per-package field mappings; nil means not written yet.
type binderSet struct {
	attr   func(*bctx) (attr.Params, error)
	combat func(*bctx) (combat.Params, error)
	skill  func(*bctx) (skill.Params, error)
	loot   func(*bctx) (loot.Params, error)
	pk     func(*bctx) (pk.Params, error)
	realm  func(*bctx) (realm.Params, error)
	item   func(*bctx) (item.Params, error)
	forge  func(*bctx) (forge.Params, error)
	soul   func(*bctx) (soul.Params, error)
	econ   func(*bctx) (econ.Params, error)
}

// mapped reports whether p has a field mapping.
func mapped(p Package) bool {
	switch p {
	case Attr:
		return binders.attr != nil
	case Combat:
		return binders.combat != nil
	case Skill:
		return binders.skill != nil
	case Loot:
		return binders.loot != nil
	case PK:
		return binders.pk != nil
	case Realm:
		return binders.realm != nil
	case Item:
		return binders.item != nil
	case Forge:
		return binders.forge != nil
	case Soul:
		return binders.soul != nil
	case Econ:
		return binders.econ != nil
	}
	return false
}

// binders is filled by the per-package files as their data lands.
var binders = binderSet{
	attr:   bindAttr,
	combat: func(c *bctx) (combat.Params, error) { return bindCombat(c.src) },
	skill:  bindSkill,
	realm:  bindRealm,
	item:   bindItem,
	forge:  bindForge,
	soul:   bindSoul,
	loot:   bindLoot,
	pk:     bindPK,
	econ:   bindEcon,
}
