// Package commitpool runs the map loops' asset requests outside the loops
// (P2-B04; 05_technology/02 §1.1 异步提交与 pending 态). A loop hands it a
// command, a result query or a view load and returns at once; a worker runs
// the command as one executor command (one database transaction), queries a
// timed-out command again before reporting UNKNOWN, and calls the loop's
// done callback with the answer.
//
// One character's requests always go to the same worker queue, so they run
// in submission order (character_asset_seq; the executor's lanes order them
// within the database).
//
// The package does not import the world: cmd/shj-gameserver adapts it to
// the world's port.AssetKernel.
package commitpool

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// ErrBusy: the character's worker queue is full; the request was not taken
// and done will not be called.
var ErrBusy = errors.New("commitpool: commit queue full")

// Executor is the asset transaction executor (tx.Executor).
type Executor interface {
	Execute(ctx context.Context, cmd tx.Command) tx.Reply
	Query(ctx context.Context, k tx.Key) *pb.AssetResultQueryReply
}

// Accounts resolves a character's account (persist/itemdb).
type Accounts interface {
	AccountOf(ctx context.Context, character int64) (int64, error)
}

// Views reads a character's read-only asset view from the database.
type Views interface {
	ReadView(ctx context.Context, character, account int64, kinds []pb.AssetViewKind) (*pb.AssetViewSync, error)
}

// Scopes tells a command's scope from its registered handler (tx.Registry).
type Scopes interface {
	Lookup(op pb.AssetOperation) (tx.Handler, bool)
}

// Config are the pool's engineering sizes, from ASSET-TX-V1 (tx.Params).
type Config struct {
	Workers  int
	QueueCap int // all workers together
	// UnknownAttempts queries an UNKNOWN command again this many times,
	// UnknownBackoff apart, before reporting UNKNOWN.
	UnknownAttempts int
	UnknownBackoff  time.Duration
}

// Deps are the pool's collaborators. Sleep waits between UNKNOWN queries
// (nil: a timer).
type Deps struct {
	Executor Executor
	Accounts Accounts
	Views    Views
	Scopes   Scopes
	Clock    clock.Clock
	Sleep    func(ctx context.Context, d time.Duration) error
	// Ensurer creates a character's missing initial containers and wallets
	// before its first view or command in this process (P2-B05: characters
	// made before the bag existed); nil skips it.
	Ensurer Ensurer
	// Decorate fills a view's configuration-derived fields (name keys,
	// categories, store blocks, capacity breakdown: domain/inventory
	// Catalog) in every view, command result and query result this pool
	// answers; nil leaves views as read.
	Decorate func(v *pb.AssetViewSync)
	// Paths are stage recorders of asset commands that run outside the
	// pool, listed by name in Latency.Paths (总指挥 2026-12-31: the ground
	// pickup, "LOOT_PICKUP"). Nil: none.
	Paths map[string]*StageRecorder
}

// Ensurer creates whatever initial assets a character lacks; running it
// again creates nothing (persist/assetinit.Backfill).
type Ensurer interface {
	EnsureAssets(ctx context.Context, character, account int64) error
}

// Request is one loop request: exactly one of Command, Query and View.
type Request struct {
	Character      int64
	RequestID      string
	Tick           uint64
	ReceivedUnixMs int64
	Command        *pb.AssetCommand
	Query          *pb.AssetResultQuery
	View           *pb.AssetViewRequest
	Reserved       map[string]int64
	// Refused: the loop rejected Command with this code; the executor
	// stores it (tx.Command.Refused).
	Refused pb.ErrorCode
	// NPC: the configured npc_id the loop resolved (tx.Command.NPC,
	// ISS-306⑤).
	NPC string
}

// Reply answers a Request.
type Reply struct {
	Result     *pb.AssetCommandResult
	QueryReply *pb.AssetResultQueryReply
	View       *pb.AssetViewSync
	Err        error
}

type job struct {
	req  Request
	view bool
	done func(Reply)
	// enq is when the request entered its worker queue (queue latency).
	enq time.Time
}

// Pool is the commit worker pool.
type Pool struct {
	cfg    Config
	d      Deps
	queues []chan job
	m      counters
	lat    latency
	paths  []namedPath
	// ensured holds the characters whose initial assets were checked in
	// this process.
	ensured sync.Map
}

// ensure runs the Ensurer once per character per process; a failure is
// retried on the next request.
func (p *Pool) ensure(ctx context.Context, character, account int64) error {
	if p.d.Ensurer == nil {
		return nil
	}
	if _, done := p.ensured.Load(character); done {
		return nil
	}
	if err := p.d.Ensurer.EnsureAssets(ctx, character, account); err != nil {
		return err
	}
	p.ensured.Store(character, true)
	return nil
}

// New checks the configuration and builds the queues; Run starts the
// workers.
func New(cfg Config, d Deps) (*Pool, error) {
	if cfg.Workers < 1 || cfg.QueueCap < cfg.Workers || cfg.UnknownAttempts < 0 || cfg.UnknownBackoff <= 0 {
		return nil, fmt.Errorf("commitpool: bad config %+v", cfg)
	}
	if d.Executor == nil || d.Accounts == nil || d.Views == nil || d.Scopes == nil || d.Clock == nil {
		return nil, errors.New("commitpool: missing dependency")
	}
	if d.Sleep == nil {
		d.Sleep = sleep
	}
	paths, err := checkPaths(d.Paths)
	if err != nil {
		return nil, err
	}
	p := &Pool{cfg: cfg, d: d, queues: make([]chan job, cfg.Workers), paths: paths}
	for i := range p.queues {
		p.queues[i] = make(chan job, cfg.QueueCap/cfg.Workers)
	}
	p.m.init()
	p.lat.init()
	return p, nil
}

// Submit queues a command or a result query; it never blocks.
func (p *Pool) Submit(req Request, done func(Reply)) error {
	return p.enqueue(job{req: req, done: done})
}

// LoadView queues a view load; it never blocks.
func (p *Pool) LoadView(req Request, done func(Reply)) error {
	return p.enqueue(job{req: req, view: true, done: done})
}

func (p *Pool) enqueue(j job) error {
	q := p.queues[uint64(j.req.Character)%uint64(len(p.queues))]
	j.enq = p.d.Clock.Now()
	select {
	case q <- j:
		return nil
	default:
		p.m.queueFull.Add(1)
		return ErrBusy
	}
}

// Run runs the workers until ctx ends; requests still queued then are
// dropped (their loops void the marks on restart, §1.1 failure 4).
func (p *Pool) Run(ctx context.Context) {
	done := make(chan struct{}, len(p.queues))
	for _, q := range p.queues {
		go func() {
			defer func() { done <- struct{}{} }()
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-q:
					p.serve(ctx, j)
				}
			}
		}()
	}
	for range p.queues {
		<-done
	}
}

// drainOnce serves everything queued now on the caller's goroutine (tests).
func (p *Pool) drainOnce(ctx context.Context) {
	for _, q := range p.queues {
		for {
			select {
			case j := <-q:
				p.serve(ctx, j)
				continue
			default:
			}
			break
		}
	}
}

func (p *Pool) serve(ctx context.Context, j job) {
	var r Reply
	switch {
	case j.view:
		r = p.view(ctx, j.req)
	case j.req.Query != nil:
		r = Reply{QueryReply: p.query(ctx, j.req)}
	default:
		taken := p.d.Clock.Now()
		r = p.decorate(Reply{Result: p.command(ctx, j.req)})
		p.timeCommand(j, taken)
		j.done(r)
		return
	}
	j.done(p.decorate(r))
}

// timeCommand records a command's queue time (enqueue to a worker taking
// it) and total time (enqueue to its decorated result, before done).
func (p *Pool) timeCommand(j job, taken time.Time) {
	queue, total := taken.Sub(j.enq), p.d.Clock.Now().Sub(j.enq)
	p.lat.each(j.req.Command.GetOperation(), func(s *stageHists) {
		s.queue.record(queue)
		s.total.record(total)
	})
}

// decorate fills the configuration-derived fields of every view in r.
func (p *Pool) decorate(r Reply) Reply {
	if p.d.Decorate == nil {
		return r
	}
	for _, v := range []*pb.AssetViewSync{r.View, r.Result.GetViews(), r.QueryReply.GetResult().GetViews()} {
		if v != nil {
			p.d.Decorate(v)
		}
	}
	return r
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
