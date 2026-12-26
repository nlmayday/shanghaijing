// Package assets is a map loop's asset gateway (P2-S04 资产命令流, P2-B04;
// 05_technology/02 §1.1). The loop accepts an asset command, checks the world
// preconditions, marks the command's targets pending, reserves its debit,
// answers "in progress" at once and hands the command to the asset kernel,
// which commits it in one database transaction outside the loop. The
// kernel's reply comes back through an inbox the loop drains every tick, so
// the loop never waits on the database and keeps no asset facts: only the
// pending marks and reservations of in-flight commands.
//
// A Gate is owned by one map loop and, except for the kernel's done
// callbacks (which only append to the inbox), is used on that loop's
// goroutine.
package assets

import (
	"errors"
	"slices"
	"sync"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Config wires a Gate.
type Config struct {
	Kernel   port.AssetKernel
	Downlink port.Downlink
	// Precheck checks the world state preconditions of a command (the P2-S04
	// table, A line) on the loop before anything is marked; a non-zero code
	// rejects the command. Nil accepts every command.
	Precheck func(c port.CharacterID, cmd *pb.AssetCommand) pb.ErrorCode
	// NPCOf resolves the configured npc_id of the NPC a command names
	// (ISS-306⑤), passed to the kernel with the command. Nil names none.
	NPCOf func(c port.CharacterID, cmd *pb.AssetCommand) string
}

// Gate is one map loop's asset state.
type Gate struct {
	cfg   Config
	chars map[port.CharacterID]*charState
	gen   uint64 // last generation handed out; replies to an older one are dropped
	used  UsedFunc
	// committed is the hook for other committed commands (P2-A15).
	committed CommittedFunc
	// deferred lets the scene take a command first (hold.go, P2-A16).
	deferred DeferFunc
	// orphans are watched uses of characters that left (orphan.go).
	orphans  map[orphanKey]*pending
	orphaned OrphanFunc

	mu    sync.Mutex
	inbox []reply
}

// charState is one character's in-flight commands on this loop.
type charState struct {
	gen     uint64
	conn    port.ConnID
	order   []string            // pending request IDs in acceptance order
	pend    map[string]*pending // by request ID
	targets map[string]string   // target ID -> pending request ID
	items   map[string]string   // item ID -> template, from the relayed views (use.go)
}

type pending struct {
	mark     *pb.PendingMark
	cmd      *pb.AssetCommand
	currency string
	amount   int64
	unknown  bool // the kernel answered UNKNOWN: kept until a query settles it
}

type replyKind uint8

const (
	replyCommand replyKind = iota + 1
	replyQuery
	replyView
)

// reply is a kernel answer waiting in the inbox for the loop.
type reply struct {
	kind      replyKind
	char      port.CharacterID
	gen       uint64
	requestID string // the envelope request_id the answer echoes
	body      port.AssetReply
	entries   []*pb.WalletEntryView // a refresh's ledger rows, pushed after the view
}

// New checks the parts.
func New(cfg Config) (*Gate, error) {
	if cfg.Kernel == nil || cfg.Downlink == nil {
		return nil, errors.New("assets: nil kernel or downlink")
	}
	return &Gate{cfg: cfg, chars: map[port.CharacterID]*charState{}}, nil
}

// SetPrecheck installs the world state precondition check (Config.Precheck)
// of the scene that owns the gate; the scene is built after the gate, so it
// hands its check over when it takes the gate (P2-A17). Call it on the
// loop, before the first command.
func (g *Gate) SetPrecheck(fn func(c port.CharacterID, cmd *pb.AssetCommand) pb.ErrorCode) {
	g.cfg.Precheck = fn
}

// Track records the character's connection so pushes (refresh notices) can
// reach it before it sends any asset payload. Entering a map starts with no
// pending marks (§1.1 failure 4: a new loop voids every old mark).
func (g *Gate) Track(c port.CharacterID, conn port.ConnID) {
	g.state(c, conn)
}

// Forget drops a character that left the loop with its marks and
// reservations; replies still on their way for it are discarded.
func (g *Gate) Forget(c port.CharacterID) {
	delete(g.chars, c)
}

// PendingCount is the number of the character's in-flight commands.
func (g *Gate) PendingCount(c port.CharacterID) int {
	if st := g.chars[c]; st != nil {
		return len(st.order)
	}
	return 0
}

// Reserved is the total each currency the character's in-flight commands
// reserve.
func (g *Gate) Reserved(c port.CharacterID) map[string]int64 {
	out := map[string]int64{}
	if st := g.chars[c]; st != nil {
		for _, p := range st.pend {
			if p.amount > 0 {
				out[p.currency] += p.amount
			}
		}
	}
	return out
}

// Refresh reloads the character's view after its assets changed without a
// command of its own (a kill credit, a GM grant, an expiry) and pushes it.
// A lost notice changes no facts: commands are always checked by the kernel
// against the database. entries are the ledger rows the change committed
// (P2-C12b): they follow the reloaded view in an incremental sync
// (AssetViewSync.wallet_entries), also when the reload fails.
func (g *Gate) Refresh(c port.CharacterID, kinds []pb.AssetViewKind, entries ...*pb.WalletEntryView) {
	st := g.chars[c]
	if st == nil {
		return
	}
	req := port.AssetRequest{Character: c, View: &pb.AssetViewRequest{Kinds: kinds}}
	done := g.doneFunc(replyView, c, st.gen, "")
	if len(entries) > 0 {
		rows := slices.Clone(entries)
		done = func(r port.AssetReply) {
			g.mu.Lock()
			g.inbox = append(g.inbox, reply{kind: replyView, char: c, gen: st.gen, body: r, entries: rows})
			g.mu.Unlock()
		}
	}
	if err := g.cfg.Kernel.LoadAssetView(req, done); err != nil && len(entries) > 0 {
		done(port.AssetReply{Err: err})
	}
}

// Handle processes an asset payload (AssetCommand, PickupRequest,
// AssetResultQuery, AssetViewRequest) and reports whether it was one.
func (g *Gate) Handle(tick uint64, cmd *port.Command) bool {
	env := cmd.Envelope
	switch p := env.GetPayload().(type) {
	case *pb.Envelope_AssetCommand:
		g.command(tick, cmd, p.AssetCommand)
	case *pb.Envelope_PickupRequest:
		g.command(tick, cmd, pickupCommand(env.GetRequestId(), p.PickupRequest))
	case *pb.Envelope_AssetResultQuery:
		g.query(tick, cmd, p.AssetResultQuery)
	case *pb.Envelope_AssetViewRequest:
		g.view(tick, cmd, p.AssetViewRequest)
	default:
		return false
	}
	return true
}

func (g *Gate) state(c port.CharacterID, conn port.ConnID) *charState {
	st := g.chars[c]
	if st == nil {
		g.gen++
		st = &charState{gen: g.gen, pend: map[string]*pending{}, targets: map[string]string{}}
		g.chars[c] = st
	}
	if conn != "" {
		st.conn = conn
	}
	return st
}

func (g *Gate) command(tick uint64, cmd *port.Command, ac *pb.AssetCommand) {
	st := g.state(cmd.Character, cmd.Conn)
	req := ac.GetRequestId()
	if req == "" || req != cmd.Envelope.GetRequestId() {
		g.refuse(tick, st, req, ac, pb.AssetResult_ASSET_RESULT_FAILED_FINAL, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
		return
	}
	if p := st.pend[req]; p != nil { // a resend while pending: answer the state again
		g.sendPending(tick, st, req, p.mark)
		return
	}
	if g.taken(tick, cmd, st, ac) {
		return
	}
	g.submit(tick, cmd, st, ac)
}

// submit checks a command against the world and the pending marks, marks
// it and hands it to the kernel.
func (g *Gate) submit(tick uint64, cmd *port.Command, st *charState, ac *pb.AssetCommand) {
	req := ac.GetRequestId()
	if code := g.precheck(cmd.Character, ac); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		g.reject(tick, cmd, st, ac, code)
		return
	}
	if st.held(ac.GetTargetIds()) {
		g.reject(tick, cmd, st, ac, pb.ErrorCode_ERROR_CODE_ASSET_PENDING)
		return
	}
	others := g.Reserved(cmd.Character)
	p := newPending(ac, cmd.ReceivedUnixMs)
	areq := port.AssetRequest{Character: cmd.Character, RequestID: req, Tick: tick,
		ReceivedUnixMs: cmd.ReceivedUnixMs, Command: ac, Reserved: others, NPC: g.npcOf(cmd.Character, ac)}
	if err := g.cfg.Kernel.SubmitAsset(areq, g.doneFunc(replyCommand, cmd.Character, st.gen, req)); err != nil {
		g.refuse(tick, st, req, ac, pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE, port.CodeOf(err))
		return
	}
	st.add(req, p)
	g.sendPending(tick, st, req, p.mark)
}

// reject hands a command the loop refuses to the kernel, which stores the
// rejection (or finds the result the request already has), so a resend and
// the result query get the same answer on any loop (05_technology/02 §2).
// No mark is set; the kernel's answer comes back like any result. A kernel
// that cannot take it gets the rejection answered here, unstored.
func (g *Gate) reject(tick uint64, cmd *port.Command, st *charState, ac *pb.AssetCommand, code pb.ErrorCode) {
	req := ac.GetRequestId()
	areq := port.AssetRequest{Character: cmd.Character, RequestID: req, Tick: tick,
		ReceivedUnixMs: cmd.ReceivedUnixMs, Command: ac, Refused: code}
	if err := g.cfg.Kernel.SubmitAsset(areq, g.doneFunc(replyCommand, cmd.Character, st.gen, req)); err != nil {
		g.refuse(tick, st, req, ac, pb.AssetResult_ASSET_RESULT_REJECTED, code)
	}
}

// SetNPCOf installs the NPC resolver (Config.NPCOf); the scene calls it
// with its NPC table, as it installs the precheck.
func (g *Gate) SetNPCOf(fn func(c port.CharacterID, cmd *pb.AssetCommand) string) {
	g.cfg.NPCOf = fn
}

func (g *Gate) npcOf(c port.CharacterID, ac *pb.AssetCommand) string {
	if g.cfg.NPCOf == nil {
		return ""
	}
	return g.cfg.NPCOf(c, ac)
}

func (g *Gate) precheck(c port.CharacterID, ac *pb.AssetCommand) pb.ErrorCode {
	if g.cfg.Precheck == nil {
		return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	}
	return g.cfg.Precheck(c, ac)
}

func (g *Gate) query(tick uint64, cmd *port.Command, q *pb.AssetResultQuery) {
	st := g.state(cmd.Character, cmd.Conn)
	envReq := cmd.Envelope.GetRequestId()
	id := q.GetRequestId()
	if id == "" {
		g.sendQueryReply(tick, st, envReq, &pb.AssetResultQueryReply{ErrorCode: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT})
		return
	}
	if p := st.pend[id]; p != nil && !p.unknown { // still committing on this loop
		g.sendQueryReply(tick, st, envReq, &pb.AssetResultQueryReply{RequestId: id,
			Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS})
		return
	}
	areq := port.AssetRequest{Character: cmd.Character, RequestID: id, Tick: tick,
		ReceivedUnixMs: cmd.ReceivedUnixMs, Query: q}
	if err := g.cfg.Kernel.SubmitAsset(areq, g.doneFunc(replyQuery, cmd.Character, st.gen, envReq)); err != nil {
		g.sendQueryReply(tick, st, envReq, &pb.AssetResultQueryReply{RequestId: id, ErrorCode: port.CodeOf(err)})
	}
}

func (g *Gate) view(tick uint64, cmd *port.Command, v *pb.AssetViewRequest) {
	st := g.state(cmd.Character, cmd.Conn)
	envReq := cmd.Envelope.GetRequestId()
	areq := port.AssetRequest{Character: cmd.Character, RequestID: envReq, Tick: tick,
		ReceivedUnixMs: cmd.ReceivedUnixMs, View: v}
	if err := g.cfg.Kernel.LoadAssetView(areq, g.doneFunc(replyView, cmd.Character, st.gen, envReq)); err != nil {
		g.sendError(tick, st, envReq, err)
	}
}

// doneFunc is the kernel's callback: it runs on a kernel goroutine and only
// queues the answer for the loop.
func (g *Gate) doneFunc(kind replyKind, c port.CharacterID, gen uint64, envReq string) func(port.AssetReply) {
	return func(r port.AssetReply) {
		g.mu.Lock()
		g.inbox = append(g.inbox, reply{kind: kind, char: c, gen: gen, requestID: envReq, body: r})
		g.mu.Unlock()
	}
}

func newPending(ac *pb.AssetCommand, sinceMs int64) *pending {
	p := &pending{cmd: ac, mark: &pb.PendingMark{RequestId: ac.GetRequestId(), Operation: ac.GetOperation(),
		TargetIds: ac.GetTargetIds(), SinceUnixMs: sinceMs}}
	p.currency, p.amount = debit(ac)
	return p
}

// debit is the amount a command reserves while it is in flight (§1.1
// reserved_amount). Only debits whose currency the command names are
// reserved here; the transaction checks every debit against the database.
func debit(ac *pb.AssetCommand) (string, int64) {
	if b := ac.GetShopBuy(); b != nil && b.GetExpectedPrice() > 0 {
		return b.GetCurrencyId(), b.GetExpectedPrice()
	}
	if b := ac.GetShopBuyback(); b != nil && b.GetExpectedPrice() > 0 {
		if b.GetCurrencyId() == "" {
			return buybackDefaultCurrency, b.GetExpectedPrice()
		}
		return b.GetCurrencyId(), b.GetExpectedPrice()
	}
	return "", 0
}

// buybackDefaultCurrency is ShopBuyback's currency when the client names
// none (asset_commands.proto: empty means spirit stone; NPC sales pay in
// spirit stone, 24 §8).
const buybackDefaultCurrency = "spirit_stone"

// pickupCommand turns a PickupRequest into the PICKUP asset command over its
// drop IDs, a repeated ID counted once (world_loot.proto).
func pickupCommand(requestID string, p *pb.PickupRequest) *pb.AssetCommand {
	seen := make(map[string]bool, len(p.GetDropIds()))
	ids := make([]string, 0, len(p.GetDropIds()))
	for _, id := range p.GetDropIds() {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return &pb.AssetCommand{RequestId: requestID, Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP, TargetIds: ids}
}

func (st *charState) held(targets []string) bool {
	for _, t := range targets {
		if _, ok := st.targets[t]; ok {
			return true
		}
	}
	return false
}

func (st *charState) add(req string, p *pending) {
	st.pend[req] = p
	st.order = append(st.order, req)
	for _, t := range p.mark.GetTargetIds() {
		st.targets[t] = req
	}
}

func (st *charState) clear(req string) bool {
	p := st.pend[req]
	if p == nil {
		return false
	}
	delete(st.pend, req)
	for _, t := range p.mark.GetTargetIds() {
		if st.targets[t] == req {
			delete(st.targets, t)
		}
	}
	for i, r := range st.order {
		if r == req {
			st.order = append(st.order[:i:i], st.order[i+1:]...)
			break
		}
	}
	return true
}
