//go:build shjrange

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Range-only realm node changes (总指挥 2026-12-29): the range has no asset
// kernel, so SetTestRealmNode is served by an in-memory progress reader the
// world rereads (the same RefreshProgress the dev host's command uses), and
// "all slots open" is a node chosen from the configuration.
const (
	// envRangeAllSlots, when set (any non-empty value), starts the test
	// character at the lowest node that opens every skill bar slot.
	envRangeAllSlots = "SHJ_RANGE_ALL_SLOTS"
	// rangeOpenSlotsPath moves the running test character to that node.
	rangeOpenSlotsPath = "/range/v1/open-all-slots"
)

// rangeProgress is the range's growth reader: per-character nodes set by
// SetTestRealmNode over a base reader (SHJ_RANGE_NODE) and a floor (the
// all-slots node). It outlives a configuration reload.
type rangeProgress struct {
	mu      sync.Mutex
	base    port.Growth // nil: the world's initial node
	floor   build.Node  // 0: none
	version uint64
	nodes   map[port.CharacterID]rangeNodeSet
}

type rangeNodeSet struct {
	node    build.Node
	version uint64
}

func newRangeProgress() *rangeProgress {
	return &rangeProgress{version: 1, nodes: map[port.CharacterID]rangeNodeSet{}}
}

// configure sets the base reader and the floor of a (re)assembled core.
func (g *rangeProgress) configure(base port.Growth, floor build.Node) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.base, g.floor = base, floor
}

// Progress implements port.Growth.
func (g *rangeProgress) Progress(ctx context.Context, c port.CharacterID) (port.Progress, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if s, ok := g.nodes[c]; ok {
		return port.Progress{Version: s.version, Node: s.node}, nil
	}
	var p port.Progress
	if g.base != nil {
		var err error
		if p, err = g.base.Progress(ctx, c); err != nil {
			return p, err
		}
	}
	if g.floor > p.Node {
		p = port.Progress{Version: max(p.Version, 1), Node: g.floor}
	}
	return p, nil
}

// set records c's node with a new version and returns the node before.
func (g *rangeProgress) set(ctx context.Context, c port.CharacterID, node build.Node) (build.Node, error) {
	from, err := g.Progress(ctx, c)
	if err != nil {
		return 0, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.version++
	g.nodes[c] = rangeNodeSet{node: node, version: g.version}
	return from.Node, nil
}

// allSlotsNode is the lowest node at which every skill bar slot is open
// and every active skill of every class is unlocked: the highest of the
// last slot unlock node (skill/skills via bind) and the unlock nodes of
// the skills the classes list as active (class/classes). A slot alone is
// not enough: a skill still needs its own unlock node to be equipped.
func allSlotsNode(snap *gamedata.Snapshot) (build.Node, error) {
	b := bind.Bind(snap)
	if !b.Skill.OK() {
		return 0, fmt.Errorf("skill parameters: %w", b.Skill.Err)
	}
	n := b.Skill.Params.SlotUnlockNodes
	if len(n) == 0 {
		return 0, fmt.Errorf("skill parameters have no slot unlock nodes")
	}
	node := n[len(n)-1]
	unlock := map[string]build.Node{}
	for _, c := range b.Skill.Params.Skills {
		unlock[string(c.SkillID)] = c.UnlockNode
	}
	for _, class := range snap.ActiveRows("class/classes") {
		ids, _ := class["active_skill_ids"].([]any)
		for _, id := range ids {
			s, _ := id.(string)
			node = max(node, unlock[s])
		}
	}
	return node, nil
}

// rangeRealmNodes serves gmapi.RealmNodeSetter in the range: validate the
// node against the realm table, record it, ask the world to reread. The
// same request_id returns the first result.
type rangeRealmNodes struct {
	progress *rangeProgress
	realm    rrealm.Params
	refresh  func(int64) (bool, error)

	mu   sync.Mutex
	seen map[string]*pb.SetTestRealmNodeResponse
}

func (r *rangeRealmNodes) SetTestRealmNode(ctx context.Context, _ port.GMCaller, req *pb.SetTestRealmNodeRequest) (*pb.SetTestRealmNodeResponse, error) {
	char, err := strconv.ParseInt(req.GetCharacterId(), 10, 64)
	if err != nil || char <= 0 {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "character_id %q", req.GetCharacterId())
	}
	key := req.GetCharacterId() + "/" + req.GetRequestId()
	r.mu.Lock()
	defer r.mu.Unlock()
	if prev, ok := r.seen[key]; ok {
		return prev, nil
	}
	node := build.Node(req.GetNode())
	if _, err := rrealm.Anchors(r.realm, node); err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "node %d is not in realm/realm_nodes", req.GetNode())
	}
	from, err := r.progress.set(ctx, port.CharacterID(char), node)
	if err != nil {
		return nil, err
	}
	refreshed, err := r.refresh(char)
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "refresh progress: %v", err)
	}
	resp := &pb.SetTestRealmNodeResponse{FromNode: uint32(from), ToNode: uint32(node), ProgressRefreshed: refreshed}
	r.seen[key] = resp
	return resp, nil
}

// serveOpenAllSlots moves the test character to the all-slots node.
func (r *rangeProc) serveOpenAllSlots(w http.ResponseWriter, q *http.Request) {
	r.reload.Lock()
	core := r.core.Load()
	r.reload.Unlock()
	node, err := allSlotsNode(core.a.p.snap)
	if err == nil {
		var resp *pb.SetTestRealmNodeResponse
		rid := "range-open-all-slots-" + strconv.FormatInt(r.clk.Now().UnixNano(), 10)
		if resp, err = core.nodes.SetTestRealmNode(q.Context(), r.gmCaller(), &pb.SetTestRealmNodeRequest{
			CharacterId: strconv.FormatInt(r.login.character, 10), RequestId: rid, Node: uint32(node)}); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{"node": resp.GetToNode(), "from_node": resp.GetFromNode(),
				"progress_refreshed": resp.GetProgressRefreshed()})
			return
		}
	}
	r.log.Warn(q.Context(), "range.open_all_slots.refused", slog.String("error", err.Error()))
	writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
}
