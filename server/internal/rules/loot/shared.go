package loot

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Boss shared pool (P2-A12b; 02_requirements/10 §7, §9; 11 §4; 14 §12).
// A boss's draws come from one pool that never grows with the participants
// (ResolveDeath). The pool goes to the contribution-qualified only:
//
//   - spirit stone and cultivation are fixed totals split equally among
//     them (11 §4 "组队共享资源按贡献资格切分同一总池"); the floor remainder goes
//     one unit each to the highest contributions (ties: the lower index);
//   - each ground instance (an equipment drop, the merged material stack)
//     goes to one of them drawn on RNG_LOOT weighted by the contribution
//     (14 §12 "稀有共享池按贡献抽取有限实例"); a key mechanic mark alone (zero
//     contribution) still weighs 1.
//
// The design writes neither the remainder rule nor the recipient weights
// for bosses: provisional, ISS-339.

// ErrShared: no sharer, or a negative total.
var ErrShared = errors.New("loot: invalid shared pool")

// StepRecipient names the recipient step of a shared drop in the roll path.
const StepRecipient = "LOOT_RECIPIENT"

// Recipient seeds (CONTRACT.md §2). Equipment draw k's recipient is a step
// of the draw (seqEquip + k×seqStride + SeqRecipientStep, after the unique
// pick); the merged material stack's recipient is SeqMaterialRecipient,
// past every material draw of the range.
const (
	SeqRecipientStep           uint64 = 8
	SeqMaterialRecipientOffset uint64 = 90_000
	SeqMaterialRecipient              = seqMaterial + SeqMaterialRecipientOffset
)

// SplitShared splits total equally among the sharers whose contributions
// are weights, flooring; the remainder goes one unit each to the highest
// contributions (ties: the lower index). The parts sum to total.
func SplitShared(total int64, weights []num.BPS) ([]int64, error) {
	n := int64(len(weights))
	if n == 0 || total < 0 {
		return nil, fmt.Errorf("%w: total %d among %d", ErrShared, total, n)
	}
	out := make([]int64, n)
	each := total / n
	for i := range out {
		out[i] = each
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return int(weights[b] - weights[a]) })
	for _, i := range order[:total%n] {
		out[i]++
	}
	return out, nil
}

// PickRecipient draws the index of a shared drop's recipient on RNG_LOOT
// (death event, seq), weighted by max(contribution, 1), and returns the
// step for the roll path.
func PickRecipient(s contract.Streams, deathEventID, seq uint64, weights []num.BPS) (int, contract.RollStep, error) {
	if len(weights) == 0 {
		return 0, contract.RollStep{}, fmt.Errorf("%w: no recipient", ErrShared)
	}
	w := make([]uint64, len(weights))
	for i, v := range weights {
		w[i] = uint64(max(v, 1))
	}
	st := s.Loot(deathEventID, seq)
	i, err := st.WeightedPick(w)
	if err != nil {
		return 0, contract.RollStep{}, fmt.Errorf("%w: %v", ErrShared, err)
	}
	return i, contract.RollStep{Step: StepRecipient, Stream: st.Audit(), Value: uint64(i), PoolID: "shared_recipients",
		Result: strconv.Itoa(i)}, nil
}
