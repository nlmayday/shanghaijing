// Package rng provides the three deterministic server random streams
// (02_requirements/05 section 3.3): RNG_COMBAT, RNG_LOOT and RNG_GEN.
//
// Each stream is derived from (purpose, event ID, sequence number, tag), so
// consuming values from one stream never changes another, and replaying the
// same event yields the same values. Gameplay code must not use math/rand.
//
// Algorithm (version 1), integer-only so results match on every CPU:
//
//	seed  = SHA-256("shj-rng-v1" || purpose(1 byte) || eventID(8, big-endian)
//	                || seq(8, big-endian) || len(tag)(4, big-endian) || tag)
//	state = the digest as four big-endian uint64 words
//	next  = xoshiro256** over that state
//
// Uint64N uses Lemire's multiply-and-reject method (no modulo bias);
// Float64 uses the top 53 bits; WeightedPick draws Uint64N(sum) once.
package rng

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

// Algorithm names the seed derivation and generator. Callers record it,
// together with AlgorithmVersion, in audit records.
const Algorithm = "sha256-xoshiro256**"

// AlgorithmVersion changes whenever any output for a fixed input changes.
const AlgorithmVersion = 1

// seedDomain separates this derivation from any other use of SHA-256.
const seedDomain = "shj-rng-v1"

// Purpose selects one of the three independent streams.
type Purpose uint8

// The three stream purposes.
const (
	Combat Purpose = iota + 1 // RNG_COMBAT
	Loot                      // RNG_LOOT
	Gen                       // RNG_GEN
)

// String returns the design name of the purpose, e.g. "RNG_COMBAT".
func (p Purpose) String() string {
	switch p {
	case Combat:
		return "RNG_COMBAT"
	case Loot:
		return "RNG_LOOT"
	case Gen:
		return "RNG_GEN"
	default:
		return fmt.Sprintf("RNG_UNKNOWN(%d)", uint8(p))
	}
}

func (p Purpose) valid() bool { return p >= Combat && p <= Gen }

// Audit identifies a stream and how far it has been consumed.
type Audit struct {
	Algorithm string
	Version   int
	Purpose   Purpose
	EventID   uint64
	Seq       uint64
	Tag       string
	Draws     uint64 // number of 64-bit words consumed so far
}

// Stream is a deterministic random sequence. A Stream is not safe for
// concurrent use; it belongs to the single goroutine that owns the event.
type Stream interface {
	// Uint64 returns a uniformly distributed 64-bit value.
	Uint64() uint64
	// Uint64N returns a uniform value in [0, n) without modulo bias. It panics if n == 0.
	Uint64N(n uint64) uint64
	// IntN returns a uniform value in [0, n). It panics if n <= 0.
	IntN(n int) int
	// Float64 returns a uniform value in [0, 1) with 53 bits of precision.
	Float64() float64
	// Chance reports true with probability min(num, den)/den. It panics if den == 0.
	Chance(num, den uint64) bool
	// WeightedPick returns index i with probability weights[i]/sum(weights).
	WeightedPick(weights []uint64) (int, error)
	// Audit describes the stream for audit logs.
	Audit() Audit
}

// Source is the concrete Stream implementation (xoshiro256** state).
type Source struct {
	s     [4]uint64
	audit Audit
}

// Derive returns the stream for (purpose, eventID, seq, tag). RNG_LOOT and
// RNG_GEN normally use an empty tag (see NewLoot, NewGen).
func Derive(p Purpose, eventID, seq uint64, tag string) (*Source, error) {
	if !p.valid() {
		return nil, fmt.Errorf("rng: unknown purpose %d", uint8(p))
	}
	return derive(p, eventID, seq, tag), nil
}

// NewCombat derives an RNG_COMBAT stream from a combat event, hit sequence
// number and use tag (for example "atk", "crit", "block").
func NewCombat(eventID, hitSeq uint64, tag string) *Source {
	return derive(Combat, eventID, hitSeq, tag)
}

// NewLoot derives an RNG_LOOT stream from a death event and draw index.
// Retries reuse the same death event ID.
func NewLoot(deathEventID, drawSeq uint64) *Source {
	return derive(Loot, deathEventID, drawSeq, "")
}

// NewGen derives an RNG_GEN stream from an instance-generation event and step.
func NewGen(genEventID, step uint64) *Source {
	return derive(Gen, genEventID, step, "")
}

func derive(p Purpose, eventID, seq uint64, tag string) *Source {
	var hdr [len(seedDomain) + 1 + 8 + 8 + 4]byte
	n := copy(hdr[:], seedDomain)
	hdr[n] = byte(p)
	n++
	binary.BigEndian.PutUint64(hdr[n:], eventID)
	binary.BigEndian.PutUint64(hdr[n+8:], seq)
	binary.BigEndian.PutUint32(hdr[n+16:], uint32(len(tag)))

	h := sha256.New()
	h.Write(hdr[:])
	h.Write([]byte(tag))
	var sum [sha256.Size]byte
	digest := h.Sum(sum[:0])

	r := &Source{audit: Audit{
		Algorithm: Algorithm, Version: AlgorithmVersion,
		Purpose: p, EventID: eventID, Seq: seq, Tag: tag,
	}}
	for i := range r.s {
		r.s[i] = binary.BigEndian.Uint64(digest[8*i:])
	}
	if r.s == [4]uint64{} { // all-zero state is a fixed point; never seen from SHA-256
		r.s[0] = 1
	}
	return r
}

// Uint64 implements Stream (xoshiro256**).
func (r *Source) Uint64() uint64 {
	s := &r.s
	result := bits.RotateLeft64(s[1]*5, 7) * 9
	t := s[1] << 17
	s[2] ^= s[0]
	s[3] ^= s[1]
	s[1] ^= s[2]
	s[0] ^= s[3]
	s[2] ^= t
	s[3] = bits.RotateLeft64(s[3], 45)
	r.audit.Draws++
	return result
}

// Uint64N implements Stream.
func (r *Source) Uint64N(n uint64) uint64 {
	if n == 0 {
		panic("rng: Uint64N called with n == 0")
	}
	hi, lo := bits.Mul64(r.Uint64(), n)
	if lo < n {
		threshold := -n % n // (2^64 - n) mod n
		for lo < threshold {
			hi, lo = bits.Mul64(r.Uint64(), n)
		}
	}
	return hi
}

// IntN implements Stream.
func (r *Source) IntN(n int) int {
	if n <= 0 {
		panic("rng: IntN called with n <= 0")
	}
	return int(r.Uint64N(uint64(n)))
}

// Float64 implements Stream. The conversion is exact, so it is identical on
// every architecture.
func (r *Source) Float64() float64 {
	return float64(r.Uint64()>>11) * 0x1p-53
}

// Chance implements Stream. It always consumes one draw, even when the
// outcome is certain, so the draw count does not depend on the inputs.
func (r *Source) Chance(num, den uint64) bool {
	if den == 0 {
		panic("rng: Chance called with den == 0")
	}
	return r.Uint64N(den) < num
}

// Errors returned by WeightedPick.
var (
	ErrNoWeights      = errors.New("rng: weighted pick needs at least one positive weight")
	ErrWeightOverflow = errors.New("rng: weights sum overflows uint64")
)

// WeightedPick implements Stream. On error it consumes nothing.
func (r *Source) WeightedPick(weights []uint64) (int, error) {
	var total uint64
	for _, w := range weights {
		sum, carry := bits.Add64(total, w, 0)
		if carry != 0 {
			return 0, ErrWeightOverflow
		}
		total = sum
	}
	if total == 0 {
		return 0, ErrNoWeights
	}
	x := r.Uint64N(total)
	for i, w := range weights {
		if x < w {
			return i, nil
		}
		x -= w
	}
	return 0, errors.New("rng: weighted pick fell through") // unreachable
}

// Audit implements Stream.
func (r *Source) Audit() Audit { return r.audit }
