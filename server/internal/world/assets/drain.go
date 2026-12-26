package assets

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Drain applies the kernel answers that arrived since the last call; the
// loop calls it once per tick.
func (g *Gate) Drain(tick uint64) {
	g.mu.Lock()
	batch := g.inbox
	g.inbox = nil
	g.mu.Unlock()
	for i := range batch {
		r := &batch[i]
		st := g.chars[r.char]
		if st == nil || st.gen != r.gen { // the character left; its marks are gone
			g.applyOrphan(r)
			continue
		}
		switch r.kind {
		case replyCommand:
			g.applyResult(tick, st, r)
		case replyQuery:
			g.applyQuery(tick, st, r)
		case replyView:
			g.applyView(tick, st, r)
		}
	}
}

func (g *Gate) applyResult(tick uint64, st *charState, r *reply) {
	res := r.body.Result
	if res == nil { // no answer from the kernel: the outcome is not known
		res = &pb.AssetCommandResult{RequestId: r.requestID, Result: pb.AssetResult_ASSET_RESULT_UNKNOWN,
			ErrorCode: port.CodeOf(r.body.Err)}
	}
	if res.GetResult() == pb.AssetResult_ASSET_RESULT_UNKNOWN {
		if p := st.pend[r.requestID]; p != nil {
			p.unknown = true
		}
	} else {
		g.settled(r.char, st, st.pend[r.requestID], res)
		st.learn(res.GetViews())
		st.clear(r.requestID)
		ensureCleared(res, r.requestID)
	}
	g.send(st, envelope(tick, r.requestID, &pb.Envelope_AssetCommandResult{AssetCommandResult: res}))
}

func (g *Gate) applyQuery(tick uint64, st *charState, r *reply) {
	qr := r.body.QueryReply
	if qr == nil {
		g.sendError(tick, st, r.requestID, r.body.Err)
		return
	}
	id := qr.GetRequestId()
	p := st.pend[id]
	dropped := false
	switch qr.GetStatus() {
	case pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND:
		if res := qr.GetResult(); res != nil && res.GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN {
			g.settled(r.char, st, p, res)
			st.learn(res.GetViews())
			st.clear(id)
			ensureCleared(res, id)
		}
	case pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND:
		// An UNKNOWN command the kernel has finished without a stored
		// result was never committed: it is no longer pending.
		dropped = p != nil && p.unknown && st.clear(id)
	}
	g.send(st, envelope(tick, r.requestID, &pb.Envelope_AssetResultQueryReply{AssetResultQueryReply: qr}))
	if dropped {
		g.send(st, envelope(tick, "", &pb.Envelope_AssetViewSync{AssetViewSync: &pb.AssetViewSync{PendingCleared: []string{id}}}))
	}
}

func (g *Gate) applyView(tick uint64, st *charState, r *reply) {
	defer g.sendEntries(tick, st, r.entries)
	v := r.body.View
	if v == nil {
		if r.requestID != "" { // a failed refresh push is dropped: the next one carries it
			g.sendError(tick, st, r.requestID, r.body.Err)
		}
		return
	}
	st.learn(v)
	g.overlay(st, v)
	g.send(st, envelope(tick, r.requestID, &pb.Envelope_AssetViewSync{AssetViewSync: v}))
}

// sendEntries pushes a refresh's ledger rows in an incremental sync
// (P2-C12b); none sends nothing.
func (g *Gate) sendEntries(tick uint64, st *charState, entries []*pb.WalletEntryView) {
	if len(entries) > 0 {
		g.send(st, envelope(tick, "", &pb.Envelope_AssetViewSync{AssetViewSync: &pb.AssetViewSync{WalletEntries: entries}}))
	}
}

// overlay adds the loop's in-flight state to a view read from the database:
// every pending command (FR-NET-002 reconnect), the pending request on its
// targets and each wallet's reservation.
func (g *Gate) overlay(st *charState, v *pb.AssetViewSync) {
	if v.GetFull() {
		v.Pending = make([]*pb.PendingMark, 0, len(st.order))
		for _, req := range st.order {
			v.Pending = append(v.Pending, st.pend[req].mark)
		}
		if !slices.Contains(v.KindsIncluded, pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_MARKS) {
			v.KindsIncluded = append(v.KindsIncluded, pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_MARKS)
		}
	}
	for _, s := range v.GetStacks() {
		s.PendingRequestId = st.targets[s.GetStackId()]
	}
	for _, it := range v.GetItems() {
		it.PendingRequestId = st.targets[it.GetInstanceId()]
	}
	reserved := map[string]int64{}
	for _, p := range st.pend {
		if p.amount > 0 {
			reserved[p.currency] += p.amount
		}
	}
	for _, w := range v.GetWallets() {
		w.Reserved = reserved[w.GetCurrencyId()]
	}
}

// ensureCleared keeps the terminal-result rule (P2-S07c): views carry the
// request in pending_cleared.
func ensureCleared(res *pb.AssetCommandResult, req string) {
	if res.Views == nil {
		res.Views = &pb.AssetViewSync{}
	}
	if !slices.Contains(res.Views.PendingCleared, req) {
		res.Views.PendingCleared = append(res.Views.PendingCleared, req)
	}
}

// refuse answers a command the loop rejects without the kernel: a terminal
// result that leaves no mark.
func (g *Gate) refuse(tick uint64, st *charState, req string, ac *pb.AssetCommand, r pb.AssetResult, code pb.ErrorCode) {
	res := &pb.AssetCommandResult{RequestId: req, Operation: ac.GetOperation(), Result: r, ErrorCode: code}
	ensureCleared(res, req)
	g.send(st, envelope(tick, req, &pb.Envelope_AssetCommandResult{AssetCommandResult: res}))
}

func (g *Gate) sendPending(tick uint64, st *charState, req string, m *pb.PendingMark) {
	g.send(st, envelope(tick, req, &pb.Envelope_AssetViewSync{AssetViewSync: &pb.AssetViewSync{Pending: []*pb.PendingMark{m}}}))
}

func (g *Gate) sendQueryReply(tick uint64, st *charState, envReq string, qr *pb.AssetResultQueryReply) {
	g.send(st, envelope(tick, envReq, &pb.Envelope_AssetResultQueryReply{AssetResultQueryReply: qr}))
}

func (g *Gate) sendError(tick uint64, st *charState, envReq string, err error) {
	code := port.CodeOf(err)
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		code = pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	g.send(st, envelope(tick, envReq, &pb.Envelope_Error{Error: &pb.ErrorReply{Code: code}}))
}

// envelope builds one downstream frame; the payload argument is one of the
// generated Envelope_* wrappers.
func envelope[P interface {
	*pb.Envelope_AssetCommandResult | *pb.Envelope_AssetResultQueryReply | *pb.Envelope_AssetViewSync | *pb.Envelope_Error
}](tick uint64, envReq string, payload P) *pb.Envelope {
	env := &pb.Envelope{RequestId: envReq, ServerTick: tick}
	switch p := any(payload).(type) {
	case *pb.Envelope_AssetCommandResult:
		env.Payload = p
	case *pb.Envelope_AssetResultQueryReply:
		env.Payload = p
	case *pb.Envelope_AssetViewSync:
		env.Payload = p
	case *pb.Envelope_Error:
		env.Payload = p
	}
	return env
}

// send queues one frame for the character's current connection; a closed
// connection drops it (the client reloads its view on reconnect).
func (g *Gate) send(st *charState, env *pb.Envelope) {
	_ = g.cfg.Downlink.Send(st.conn, port.Outbound{Envelope: env})
}
