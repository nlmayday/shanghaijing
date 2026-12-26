package realm

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Node progression (02_requirements/06 §2, §6; P2-B09). Cultivation is
// counted inside the current node. Reaching a minor node's requirement
// moves to the next node at once, and the part above the requirement
// carries on into it: the P0 growth simulation (sim/growth.go spend) spends
// the rest of a segment at the next node, and ISS-011 fixed the rule as
// "whatever P0 does". A major-realm boundary (the last stage of a realm,
// with a next node) never advances by itself: cultivation stops at its
// requirement (nothing above it is kept, nothing in the P0 result carries
// across a breakthrough) and waits for the breakthrough, after which the
// new node starts at 0. The last node has requirement 0: nothing
// accumulates there. A reached node is never taken back.

// Errors of Breakthrough.
var (
	ErrNotBoundary = errors.New("realm: not a major-realm boundary node")
	ErrNotPerfect  = errors.New("realm: cultivation below the boundary's requirement")
)

// Progress is a character's realm node and its cultivation inside it.
type Progress struct {
	Node        build.Node
	Cultivation int64
}

// Settled is a progress after settling, with the nodes reached on the
// way, in order. Capped is the cultivation a boundary or the last node cut
// off (P2-B09c): a credit's amount reached the character as amount −
// Capped.
type Settled struct {
	Progress
	Reached []build.Node
	Capped  int64
}

// Boundary reports whether node is the last stage of its major realm and
// has a next node: the node a breakthrough leaves.
func Boundary(p Params, node build.Node) bool {
	n, err := p.node(node)
	return err == nil && n.Stage == p.NodesPerRealm && n.CultivationRequired > 0
}

// Ready reports whether pr waits at a boundary with its full requirement.
func Ready(p Params, pr Progress) bool {
	n, err := p.node(pr.Node)
	return err == nil && Boundary(p, pr.Node) && pr.Cultivation >= n.CultivationRequired
}

// Settle applies the node thresholds to a stored progress: minor nodes
// whose requirement is met advance with carry; a boundary or the last
// node caps the cultivation at its requirement. Run after every credit
// and when a threshold changed in the configuration.
func Settle(p Params, pr Progress) (Settled, error) {
	if pr.Cultivation < 0 {
		return Settled{}, fmt.Errorf("%w: cultivation %d", ErrBadInput, pr.Cultivation)
	}
	out := Settled{Progress: pr}
	for {
		n, err := p.node(out.Node)
		if err != nil {
			return Settled{}, err
		}
		if Boundary(p, out.Node) || n.CultivationRequired == 0 {
			out.Capped = max(out.Cultivation-n.CultivationRequired, 0)
			out.Cultivation -= out.Capped
			return out, nil
		}
		if out.Cultivation < n.CultivationRequired {
			return out, nil
		}
		out.Cultivation -= n.CultivationRequired
		out.Node++
		out.Reached = append(out.Reached, out.Node)
	}
}

// Credit adds amount (≥ 0) to pr's cultivation and settles.
func Credit(p Params, pr Progress, amount int64) (Settled, error) {
	if amount < 0 {
		return Settled{}, fmt.Errorf("%w: amount %d", ErrBadInput, amount)
	}
	if pr.Cultivation < 0 {
		return Settled{}, fmt.Errorf("%w: cultivation %d", ErrBadInput, pr.Cultivation)
	}
	return Settle(p, Progress{Node: pr.Node, Cultivation: pr.Cultivation + amount})
}

// Breakthrough moves a ready boundary node into the first node of the
// next realm with 0 cultivation (02_requirements/06 §2: 大境界突破需要修为圆满).
// What else qualifies a breakthrough (trials, P3) is the caller's.
func Breakthrough(p Params, pr Progress) (Settled, error) {
	if _, err := p.node(pr.Node); err != nil {
		return Settled{}, err
	}
	if !Boundary(p, pr.Node) {
		return Settled{}, fmt.Errorf("%w: node %d", ErrNotBoundary, pr.Node)
	}
	if !Ready(p, pr) {
		return Settled{}, fmt.Errorf("%w: node %d cultivation %d", ErrNotPerfect, pr.Node, pr.Cultivation)
	}
	next := pr.Node + 1
	s, err := Settle(p, Progress{Node: next})
	if err != nil {
		return Settled{}, err
	}
	s.Reached = append([]build.Node{next}, s.Reached...)
	return s, nil
}

// Held is pr on the cultivation ledger's scale (P2-B09c; persist README
// §8.10.6): the requirements of the minor nodes passed (they advance by
// the threshold and keep it counted; a boundary's requirement was spent by
// its breakthrough) plus the cultivation inside the node. The sum of a
// character's entries equals it.
func Held(p Params, pr Progress) (int64, error) {
	if _, err := p.node(pr.Node); err != nil {
		return 0, err
	}
	total := pr.Cultivation
	for n := build.Node(1); n < pr.Node; n++ {
		if Boundary(p, n) {
			continue
		}
		req, err := Required(p, n)
		if err != nil {
			return 0, err
		}
		total += req
	}
	return total, nil
}

// Next is the node after node (CultivationState.next_node, P2-C12b): node
// + 1 while node has a requirement, 0 on the last node.
func Next(p Params, node build.Node) (build.Node, error) {
	n, err := p.node(node)
	if err != nil {
		return 0, err
	}
	if n.CultivationRequired == 0 {
		return 0, nil
	}
	return node + 1, nil
}

// Required is node's requirement to the next node (0 on the last node).
func Required(p Params, node build.Node) (int64, error) {
	n, err := p.node(node)
	if err != nil {
		return 0, err
	}
	return n.CultivationRequired, nil
}
