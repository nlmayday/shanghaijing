package commitpool

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// command runs one command to its result. A failure to read the account is
// retryable and ran nothing; a command whose key cannot be built (no
// request_id) is refused here. Everything else, a malformed body and a
// loop's refusal included, goes to the executor, which stores the final
// result (05_technology/02 §2).
func (p *Pool) command(ctx context.Context, req Request) *pb.AssetCommandResult {
	ac := req.Command
	scope := tx.ScopeCharacter
	if h, ok := p.d.Scopes.Lookup(ac.GetOperation()); ok {
		scope = h.Scope
	}
	acct, err := p.d.Accounts.AccountOf(ctx, req.Character)
	if err == nil {
		err = p.ensure(ctx, req.Character, acct)
	}
	if err != nil {
		return p.count(refused(ac, pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE, pb.ErrorCode_ERROR_CODE_UNAVAILABLE))
	}
	actor := req.Character
	if scope == tx.ScopeAccount {
		actor = acct
	}
	cmd, err := tx.FromProto(scope, actor, acct, ac, p.d.Clock.Now(), req.Tick)
	if err != nil && cmd.Malformed == nil {
		return p.count(refused(ac, pb.AssetResult_ASSET_RESULT_FAILED_FINAL, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT))
	}
	cmd.Reserved, cmd.Refused, cmd.NPC = req.Reserved, req.Refused, req.NPC
	start := p.d.Clock.Now()
	rep := p.d.Executor.Execute(ctx, cmd)
	took := p.d.Clock.Now().Sub(start)
	p.m.observe(took)
	p.lat.each(ac.GetOperation(), func(s *stageHists) {
		s.exec.record(took)
		s.transaction(rep.Stages)
	})
	res := rep.Result
	if res.GetResult() == pb.AssetResult_ASSET_RESULT_UNKNOWN {
		res = p.settle(ctx, cmd.Key, res)
	}
	return p.count(res)
}

// settle queries an UNKNOWN command again (§1.1: 超时保持 pending、按
// request_id 查询); only a stored result settles it.
func (p *Pool) settle(ctx context.Context, k tx.Key, res *pb.AssetCommandResult) *pb.AssetCommandResult {
	for range p.cfg.UnknownAttempts {
		if p.d.Sleep(ctx, p.cfg.UnknownBackoff) != nil {
			return res
		}
		q := p.d.Executor.Query(ctx, k)
		if q.GetStatus() == pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND && q.GetResult() != nil {
			return q.GetResult()
		}
	}
	return res
}

// query answers a result query in the character's results, then the
// account's (account-scope commands, DEC-2026-163①).
func (p *Pool) query(ctx context.Context, req Request) *pb.AssetResultQueryReply {
	id := req.Query.GetRequestId()
	r := p.d.Executor.Query(ctx, tx.Key{Scope: tx.ScopeCharacter, Actor: req.Character, RequestID: id})
	if r.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND {
		return r
	}
	acct, err := p.d.Accounts.AccountOf(ctx, req.Character)
	if err != nil {
		// Not readable now: the client asks again later (not "never received").
		return &pb.AssetResultQueryReply{RequestId: id, Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS}
	}
	return p.d.Executor.Query(ctx, tx.Key{Scope: tx.ScopeAccount, Actor: acct, RequestID: id})
}

func (p *Pool) view(ctx context.Context, req Request) Reply {
	acct, err := p.d.Accounts.AccountOf(ctx, req.Character)
	if err == nil {
		err = p.ensure(ctx, req.Character, acct)
	}
	if err != nil {
		return Reply{Err: fmt.Errorf("commitpool: view of %d: %w", req.Character, err)}
	}
	v, err := p.d.Views.ReadView(ctx, req.Character, acct, req.View.GetKinds())
	if err != nil {
		return Reply{Err: fmt.Errorf("commitpool: view of %d: %w", req.Character, err)}
	}
	return Reply{View: v}
}

// refused is a terminal result of a command that ran no transaction.
func refused(ac *pb.AssetCommand, r pb.AssetResult, code pb.ErrorCode) *pb.AssetCommandResult {
	return &pb.AssetCommandResult{RequestId: ac.GetRequestId(), Operation: ac.GetOperation(), Result: r, ErrorCode: code,
		Views: &pb.AssetViewSync{PendingCleared: []string{ac.GetRequestId()}}}
}

func (p *Pool) count(res *pb.AssetCommandResult) *pb.AssetCommandResult {
	if c := p.m.results[res.GetResult()]; c != nil {
		c.Add(1)
	}
	return res
}

// Metrics are the asset transaction metrics (NFR-OBS-002 "事务").
type Metrics struct {
	// Transactions counts executor runs; TxNanos is their total duration
	// and TxMaxNanos the longest.
	Transactions int64
	TxNanos      int64
	TxMaxNanos   int64
	// Results counts final results by kind (UNKNOWN after the queries).
	Results map[pb.AssetResult]int64
	// QueueFull counts requests refused by a full queue.
	QueueFull int64
}

type counters struct {
	txs, txNanos, txMax atomic.Int64
	queueFull           atomic.Int64
	results             map[pb.AssetResult]*atomic.Int64
}

func (c *counters) init() {
	c.results = map[pb.AssetResult]*atomic.Int64{}
	for v := range pb.AssetResult_name {
		if r := pb.AssetResult(v); r != pb.AssetResult_ASSET_RESULT_UNSPECIFIED {
			c.results[r] = &atomic.Int64{}
		}
	}
}

func (c *counters) observe(d time.Duration) {
	c.txs.Add(1)
	c.txNanos.Add(int64(d))
	for {
		cur := c.txMax.Load()
		if int64(d) <= cur || c.txMax.CompareAndSwap(cur, int64(d)) {
			return
		}
	}
}

// Metrics returns the counters. Safe for concurrent use.
func (p *Pool) Metrics() Metrics {
	m := Metrics{Transactions: p.m.txs.Load(), TxNanos: p.m.txNanos.Load(), TxMaxNanos: p.m.txMax.Load(),
		QueueFull: p.m.queueFull.Load(), Results: map[pb.AssetResult]int64{}}
	for r, c := range p.m.results {
		m.Results[r] = c.Load()
	}
	return m
}
