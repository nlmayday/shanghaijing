// Package id generates 64-bit identifiers for entities and events.
//
// IDs are positive int64 values so they fit PostgreSQL bigint. The real
// generator (Snowflake) is time-ordered:
//
//	bit 63      : always 0
//	bits 62..22 : milliseconds since the generator epoch (41 bits, ~69 years)
//	bits 21..12 : node number (10 bits, 0..1022; 1023 = MigrationNode, reserved for migrations and backfills)
//	bits 11..0  : per-millisecond sequence (12 bits, 4096 IDs per ms)
//
// Sequence is a deterministic counter for tests and replays.
package id

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// ID is a 64-bit identifier. Valid IDs are > 0.
type ID int64

// Bit layout of Snowflake IDs.
const (
	SeqBits  = 12
	NodeBits = 10
	TimeBits = 41
	MaxNode  = 1<<NodeBits - 1
	maxSeq   = 1<<SeqBits - 1
	nodeMask = MaxNode
	// MigrationNode (1023) is reserved for migrations and backfills, which
	// write Snowflake-format IDs in SQL (ISS-407④, 总指挥 2026-12-31;
	// migration 00058). No running generator may use it.
	MigrationNode = MaxNode
)

// ErrReservedNode: a generator asked for the node reserved for migrations.
var ErrReservedNode = errors.New("id: node 1023 is reserved for migrations and backfills")

// CheckNode accepts a node a running generator may use: 0..MaxNode except
// MigrationNode.
func CheckNode(node int) error {
	switch {
	case node < 0 || node > MaxNode:
		return fmt.Errorf("id: node %d outside [0, %d]", node, MaxNode)
	case node == MigrationNode:
		return fmt.Errorf("%w (got %d)", ErrReservedNode, node)
	}
	return nil
}

// DefaultEpoch is the time origin for Snowflake IDs.
var DefaultEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Uint64 returns the ID as an unsigned value (e.g. for RNG seeding).
func (i ID) Uint64() uint64 { return uint64(i) }

// String returns the decimal form of the ID.
func (i ID) String() string { return strconv.FormatInt(int64(i), 10) }

// Generator hands out unique IDs. Implementations are safe for concurrent use.
type Generator interface {
	Next() ID
}

// Sequence returns first, first+1, first+2, ... Use it in tests.
type Sequence struct {
	next atomic.Int64
}

// NewSequence returns a Sequence whose first ID is first.
func NewSequence(first int64) *Sequence {
	s := &Sequence{}
	s.next.Store(first)
	return s
}

// Next implements Generator.
func (s *Sequence) Next() ID { return ID(s.next.Add(1) - 1) }

// Snowflake is the time-ordered generator described in the package comment.
// IDs from one Snowflake strictly increase even if the clock steps back:
// it keeps using its last millisecond, and when 4096 IDs are used up within
// one millisecond it borrows the next one.
type Snowflake struct {
	mu     sync.Mutex
	clk    clock.Clock
	epoch  time.Time
	node   int64
	lastMs int64
	seq    int64
}

// NewSnowflake builds a generator for node (CheckNode: 0..MaxNode except
// MigrationNode) reading time from clk.
func NewSnowflake(clk clock.Clock, node int, epoch time.Time) (*Snowflake, error) {
	if clk == nil {
		return nil, errors.New("id: snowflake needs a clock")
	}
	if err := CheckNode(node); err != nil {
		return nil, err
	}
	return &Snowflake{clk: clk, epoch: epoch, node: int64(node), lastMs: -1}, nil
}

// Next implements Generator.
func (g *Snowflake) Next() ID {
	ms := g.clk.Now().Sub(g.epoch).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case ms > g.lastMs:
		g.lastMs, g.seq = ms, 0
	case g.seq < maxSeq:
		g.seq++
	default:
		g.lastMs++
		g.seq = 0
	}
	return ID(g.lastMs<<(NodeBits+SeqBits) | g.node<<SeqBits | g.seq)
}

// Split decodes a Snowflake ID into milliseconds since epoch, node and sequence.
func Split(i ID) (ms int64, node int, seq int) {
	v := int64(i)
	return v >> (NodeBits + SeqBits), int(v>>SeqBits) & nodeMask, int(v) & maxSeq
}
