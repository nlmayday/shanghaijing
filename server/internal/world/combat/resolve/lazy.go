package resolve

import (
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

// lazyStreams derives the RNG_COMBAT streams of one settlement only when a
// draw can decide something (DEC-2026-135①): a chance of 0, or a block
// roll on an unblockable hit, is false without deriving the stream. Every
// stream is seeded by (event, hit, tag) alone, so skipping one changes no
// other draw and replays stay identical; whether a stream is derived
// depends on the inputs, never on an outcome (architecture rule D5). The
// three slots are reused by every settlement of the loop, so the wrapper
// itself allocates nothing.
type lazyStreams struct {
	inner contract.Streams
	slots [3]lazyStream
}

// reset prepares the slots for one settlement; unblockable skips the
// block roll and a non-zero crit answers the crit roll without drawing
// (1 crit, −1 not; the test range's forced crit, control.go).
func (l *lazyStreams) reset(unblockable bool, crit int8) {
	for i := range l.slots {
		l.slots[i] = lazyStream{inner: l.inner}
	}
	l.slots[2].skip = unblockable
	l.slots[1].force = crit
}

// Combat implements contract.Streams.
func (l *lazyStreams) Combat(eventID, seq uint64, tag string) rng.Stream {
	i := 0
	switch tag {
	case combat.TagCrit:
		i = 1
	case combat.TagBlock:
		i = 2
	}
	s := &l.slots[i]
	s.ev, s.seq, s.tag = eventID, seq, tag
	return s
}

// Loot implements contract.Streams.
func (l *lazyStreams) Loot(eventID, seq uint64) rng.Stream { return l.inner.Loot(eventID, seq) }

// Gen implements contract.Streams.
func (l *lazyStreams) Gen(eventID, seq uint64) rng.Stream { return l.inner.Gen(eventID, seq) }

// lazyStream is one RNG_COMBAT stream derived on its first deciding draw.
type lazyStream struct {
	inner   contract.Streams
	ev, seq uint64
	tag     string
	skip    bool
	force   int8
	s       rng.Stream
}

func (l *lazyStream) get() rng.Stream {
	if l.s == nil {
		l.s = l.inner.Combat(l.ev, l.seq, l.tag)
	}
	return l.s
}

func (l *lazyStream) Uint64() uint64          { return l.get().Uint64() }
func (l *lazyStream) Uint64N(n uint64) uint64 { return l.get().Uint64N(n) }
func (l *lazyStream) IntN(n int) int          { return l.get().IntN(n) }
func (l *lazyStream) Float64() float64        { return l.get().Float64() }
func (l *lazyStream) WeightedPick(w []uint64) (int, error) {
	return l.get().WeightedPick(w)
}

// Chance is false without a derivation when it cannot be true.
func (l *lazyStream) Chance(num, den uint64) bool {
	if l.force != 0 {
		return l.force > 0
	}
	if l.s == nil && (num == 0 || l.skip) {
		return false
	}
	return l.get().Chance(num, den)
}

// Audit names the stream; an underived one has no algorithm and no draws.
func (l *lazyStream) Audit() rng.Audit {
	if l.s == nil {
		return rng.Audit{Purpose: rng.Combat, EventID: l.ev, Seq: l.seq, Tag: l.tag}
	}
	return l.s.Audit()
}
