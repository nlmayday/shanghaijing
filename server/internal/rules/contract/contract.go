// Package contract holds what the P0-S04 cross-line formula contract shares
// apart from build vocabulary: the sentinel returned by contract stubs, the
// audit record of one random draw, and the stream factory formula functions
// receive instead of deriving streams themselves.
//
// Owner: coordinator (docs/tasks/README.md §2); changed only in contract
// tasks. It is a base package: it imports only the standard library and
// platform, and every formula package may import it.
//
// Why not rules/build: P0-S04 defines build as the home of build vocabulary
// (loadout, metrics). The stub sentinel is a contract-lifecycle concern; once
// every stub is implemented nothing should reference ErrNotImplemented.
//
// # Import direction
//
// platform/importcheck enforces the layer rule: base packages (num, build,
// contract) import only std and platform; formula packages import only std,
// platform, base packages and other formula packages. Edges among formula
// packages at P0-S04 (base packages omitted):
//
//	attr, skill, pk, econ, item/band → (base only)
//	combat          → attr
//	combat/timeline → combat, skill, attr
//	realm           → attr
//	item            → combat, attr
//	soul            → combat, skill, attr
//	forge           → item
//	loot            → item, soul (request types and step constants only)
//
// pk declares the valuation interface it needs and never imports econ; econ
// satisfies it structurally. Lines may add formula-to-formula edges (e.g.
// item/band → item, forge, soul, realm) as long as the compiler finds no
// cycle; generators (item, soul, forge) must never import loot.
package contract

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
)

// ErrNotImplemented is returned by every P0-S04 stub. Test with errors.Is.
var ErrNotImplemented = errors.New("rules: not implemented (P0-S04 contract stub)")

// NotImplemented wraps ErrNotImplemented with the stub's qualified name.
func NotImplemented(fn string) error {
	return fmt.Errorf("%s: %w", fn, ErrNotImplemented)
}

// Streams hands out the three deterministic streams of 02_requirements/05
// §3.3. Formula functions take a Streams so tests can observe or replace the
// draws; production passes PlatformStreams.
type Streams interface {
	// Combat returns RNG_COMBAT for (combat event, hit sequence, use tag).
	Combat(eventID, hitSeq uint64, tag string) rng.Stream
	// Loot returns RNG_LOOT for (death event, draw index).
	Loot(deathEventID, drawSeq uint64) rng.Stream
	// Gen returns RNG_GEN for (instance-generation event, step).
	Gen(genEventID, step uint64) rng.Stream
}

// PlatformStreams derives streams with platform/rng.
type PlatformStreams struct{}

// Combat implements Streams.
func (PlatformStreams) Combat(eventID, hitSeq uint64, tag string) rng.Stream {
	return rng.NewCombat(eventID, hitSeq, tag)
}

// Loot implements Streams.
func (PlatformStreams) Loot(deathEventID, drawSeq uint64) rng.Stream {
	return rng.NewLoot(deathEventID, drawSeq)
}

// Gen implements Streams.
func (PlatformStreams) Gen(genEventID, step uint64) rng.Stream {
	return rng.NewGen(genEventID, step)
}

// RollStep audits one random decision: which stream and draw produced it and
// what it chose. Lists of RollStep form loot's roll_path, an instance's
// seed_branch (02_requirements/07 §15) and a craft's rng_proof
// (06_data/03 §5).
type RollStep struct {
	Step             string    // step name exported by the owning formula package
	Stream           rng.Audit // purpose, event ID, seq, tag, draws consumed after the step
	Value            uint64    // raw roll value (loot.roll.resolved roll_value)
	PoolID           string    // pool or table drawn from, empty for plain chances
	FilteredPoolHash string    // hash of the pool after filtering (loot.roll.resolved)
	Result           string    // chosen candidate ID; empty when the pool was empty
}
