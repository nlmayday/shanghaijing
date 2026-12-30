package main

import (
	"hash/fnv"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Pure decisions of the "hunt and loot" script (P2-D11): what the bot
// sells and stores at the camp, when its bag counts as full, and when it
// counts as stuck. The server judges every command; these only choose.

// Script tuning (test-tool values, not gameplay numbers).
const (
	// bagReserveSlots: the bot heads for the camp when this few bag slots
	// are left (one stays free for the next pickup's answer).
	bagReserveSlots = 1
	// stallCellMm is the position grid of the progress signature: walking
	// inside one cell is no progress.
	stallCellMm = 2000
	// defaultStallAfter: no change of position, target, bag, wallet or
	// step for this long counts one stall (-stall).
	defaultStallAfter = 60 * time.Second
)

// campPlan is what the bot does at the camp: sell the lowest-quality
// pieces to the NPC, store the rest in the character warehouse.
type campPlan struct {
	sell, deposit []itemRef
}

// previewCode is the first block reason of an unsellable preview
// (UNSPECIFIED when no line names one).
func previewCode(p *pb.ShopSellPreview) string {
	for _, l := range p.GetLines() {
		if r := l.GetBlockReason(); r != pb.SellBlockReason_SELL_BLOCK_REASON_UNSPECIFIED {
			return strings.TrimPrefix(r.String(), "SELL_BLOCK_REASON_")
		}
	}
	return "UNSPECIFIED"
}

// withoutSales is the plan once the NPC refuses sales: what would have
// been sold goes to the warehouse too.
func (p campPlan) withoutSales() campPlan {
	return campPlan{deposit: append(slices.Clone(p.deposit), p.sell...)}
}

// planCamp splits the bag: natural lowest-quality equipment the NPC buys
// (not test-marked, not locked, not the starter weapon) is sold; other
// equipment and material stacks the character warehouse takes are
// stored; consumables stay. Items with a command in flight are left
// alone. Both lists are sorted by ID.
func planCamp(items map[string]*pb.ItemInstanceView, stacks map[string]*pb.StackView, lowQuality string) campPlan {
	var p campPlan
	for _, it := range items {
		if it.GetLocation() != pb.ItemLocation_ITEM_LOCATION_BAG || it.GetPendingRequestId() != "" {
			continue
		}
		ref := itemRef{id: it.GetInstanceId(), amount: 1, version: it.GetVersion()}
		switch {
		case sellable(it, lowQuality):
			p.sell = append(p.sell, ref)
		case storable(it.GetStoreBlocks()):
			p.deposit = append(p.deposit, ref)
		}
	}
	for _, st := range stacks {
		if st.GetLocation() != pb.ItemLocation_ITEM_LOCATION_BAG || st.GetPendingRequestId() != "" ||
			st.GetCategory() != pb.StackCategory_STACK_CATEGORY_MATERIAL || !storable(st.GetStoreBlocks()) {
			continue
		}
		p.deposit = append(p.deposit, itemRef{id: st.GetStackId(), amount: st.GetAmount(), version: st.GetVersion()})
	}
	sort.Slice(p.sell, func(i, j int) bool { return p.sell[i].id < p.sell[j].id })
	sort.Slice(p.deposit, func(i, j int) bool { return p.deposit[i].id < p.deposit[j].id })
	return p
}

func sellable(it *pb.ItemInstanceView, lowQuality string) bool {
	return it.GetItemClass() == pb.ItemClass_ITEM_CLASS_EQUIPMENT && it.GetQualityId() == lowQuality && !it.GetTestMarked() &&
		!it.GetLocked() && it.GetSourceClass() != pb.SourceClass_SOURCE_CLASS_STARTER
}

func storable(blocks []*pb.StoreBlock) bool {
	for _, b := range blocks {
		if b.GetTarget() == pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE {
			return false
		}
	}
	return true
}

// bagFull: a known bag with at most bagReserveSlots free slots.
func bagFull(capacity, used uint32) bool {
	return capacity > 0 && used+bagReserveSlots >= capacity
}

// pickable: the drop has not expired and the bot may pick it now (its own,
// or anyone's once the protection ended).
func pickable(d *pb.GroundDrop, nowMs int64) bool {
	if d.GetExpiresAtUnixMs() > 0 && nowMs >= d.GetExpiresAtUnixMs() {
		return false
	}
	return d.GetOwnedByYou() || d.GetProtectedUntilUnixMs() <= nowMs
}

// progressSignature changes whenever the bot makes progress: its position
// cell, its target, its bag, its wallet or its script step.
func progressSignature(x, y int64, target uint64, bagCount int, wallet int64, step int) uint64 {
	h := fnv.New64a()
	for _, v := range []int64{floorDiv(x, stallCellMm), floorDiv(y, stallCellMm), int64(target), int64(bagCount), wallet, int64(step)} {
		h.Write([]byte(strconv.FormatInt(v, 10)))
		h.Write([]byte{'|'})
	}
	return h.Sum64()
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// stallWatch counts stalls: the same progress signature for a whole
// window counts one, and the window starts over.
type stallWatch struct {
	after time.Duration
	last  uint64
	since time.Time
	seen  bool
	count int
}

func newStallWatch(after time.Duration) *stallWatch { return &stallWatch{after: after} }

// observe takes the signature at now and reports whether a stall was
// counted.
func (w *stallWatch) observe(now time.Time, sig uint64) bool {
	if !w.seen || sig != w.last {
		w.seen, w.last, w.since = true, sig, now
		return false
	}
	if now.Sub(w.since) < w.after {
		return false
	}
	w.count++
	w.since = now
	return true
}

// Pace modes of the loot script (-pace).
const (
	paceFast     = "fast"
	paceStandard = "standard"
	// killsPerHourRef is the standard player's kill rate (ISS-399).
	killsPerHourRef = "param:ECO-CYCLE-V1/kills_per_hour"
)

// paceAllows reports whether one more kill keeps kills within perHour per
// hour of elapsed time (the first is always allowed; 0 is no cap).
func paceAllows(kills int, elapsed time.Duration, perHour int64) bool {
	if perHour <= 0 {
		return true
	}
	return int64(kills)*int64(time.Hour) <= int64(elapsed)*perHour
}

// paramInt reads an integer parameter value (YAML gives int or float64).
func paramInt(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case float64:
		return int64(x)
	}
	return 0
}
