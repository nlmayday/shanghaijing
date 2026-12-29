//go:build shjrange

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gateway"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/persist/memstore"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// How far east of the character's landing its dummy stands (mm), and the
// dummy's HP. The landing is the default range field's first spawn point
// (data/maps/test_range, P1-D15 follow-up). Tool settings of the local
// range, not gameplay values: a range dummy stands up again at full HP
// when it dies (P1-A19).
const (
	rangeDummyDX  = 1_500
	rangeDummyHP  = 1_000_000
	rangeGMPrefix = "range-local-"
)

// rangeCore is one assembly of the range on one configuration: world,
// account interface, gateway and GM interface over the process's memory
// store. A configuration reload builds a new core and retires the old one.
type rangeCore struct {
	a      *app
	player http.Handler
	up     atomic.Bool
	stopW  context.CancelFunc
	done   chan struct{}
	runErr error

	// nodes serves SetTestRealmNode and open-all-slots (range_progress.go).
	nodes *rangeRealmNodes

	mu      sync.Mutex
	dummies map[string]bool // range instances that have their dummy
}

// memMarks is the test mark store of the range: every account is a test
// account (memstore).
type memMarks struct {
	*memstore.Characters
	*memstore.Accounts
}

// build assembles a core on p; nothing runs until start.
func (r *rangeProc) build(p *prepared) (*rangeCore, error) {
	a := &app{p: p, log: r.log.With(log.ConfigHash(p.configHash), log.ConfigVersion(p.configVersion)), clk: r.clk,
		sink: r.sink}
	c := &rangeCore{a: a, done: make(chan struct{}), dummies: map[string]bool{}}
	reg, err := behaviors()
	if err != nil {
		return nil, err
	}
	if err := cast.CheckRegistryCreatable(p.snap, reg); err != nil {
		return nil, err
	}
	base, loadouts, err := rangeProgression(r.s.getenv)
	if err != nil {
		return nil, err
	}
	var floor build.Node
	if r.s.getenv(envRangeAllSlots) != "" {
		if floor, err = allSlotsNode(p.snap); err != nil {
			return nil, fmt.Errorf("%s: %w", envRangeAllSlots, err)
		}
	}
	r.progress.configure(base, floor)
	rb := bind.Bind(p.snap)
	if !rb.Realm.OK() {
		return nil, fmt.Errorf("realm parameters: %w", rb.Realm.Err)
	}
	c.nodes = &rangeRealmNodes{progress: r.progress, realm: rb.Realm.Params, seen: map[string]*pb.SetTestRealmNodeResponse{}}
	dl := &laterDownlink{}
	if a.world, err = world.NewService(world.Deps{Clock: r.clk, Downlink: dl, Store: r.mem.WorldState(),
		Telemetry: r.sink, Log: a.log, Behaviors: reg, Runtime: p.runtime, Growth: r.progress, Loadouts: loadouts,
		TestMarks: characterTestMarks{store: memMarks{r.mem.Characters(), r.mem.Accounts()}}}); err != nil {
		return nil, err
	}
	if a.account, err = account.NewService(p.accountCfg, account.Deps{Accounts: r.mem.Accounts(),
		Characters: r.mem.Characters(), Limiter: r.mem.Limiter(), Sessions: r.mem.Sessions(), Leases: r.mem.Leases(),
		Connections: account.ConnectionEnderFunc(dl.endOlderSessions), IDs: r.ids, Clock: r.clk, Log: a.log,
		Events: accountEvents{out: r.sink, clk: r.clk, log: a.log}}); err != nil {
		return nil, err
	}
	a.tracked = newTrackedSessions(a.world)
	if a.gateway, err = gateway.New(a.gatewayConfig(), gateway.Deps{Tickets: a.account, Router: a.world,
		Sessions: rangeSessions{trackedSessions: a.tracked, enter: c.enterRange, log: a.log},
		Leases:   r.mem.Leases(), Characters: r.mem.Characters(), TestAccounts: r.mem.Accounts(), Telemetry: r.sink,
		Clock: r.clk, Log: a.log}); err != nil {
		return nil, err
	}
	dl.set(a.gateway)
	c.nodes.refresh = progressRefreshWith(a.world)
	return c, c.finish(r)
}

// finish adds the announcement board, the GM interface, the health check
// and the player routes.
func (c *rangeCore) finish(r *rangeProc) error {
	a := c.a
	a.notices = announce.NewBoard(a.p.notices, r.mem.Announcements(), r.ids, r.clk)
	if err := a.notices.Load(context.Background()); err != nil {
		return err
	}
	var err error
	if a.gm, err = gmapi.NewDebugServer(gmapi.DebugConfig{Token: a.p.s.gmKey, World: a.world, Telemetry: r.sink,
		Clock: r.clk, Log: a.log, SessionIdle: gmSessionIdle, LogRetention: gmLogRetention, Loops: a.world,
		RealmNodes: c.nodes, Announcements: a.notices, Cases: rangeCases{configDir: r.s.configDir}}); err != nil {
		return err
	}
	a.health = newHealth(buildinfo.Get().Commit, a.p.configHash, func() []mapState {
		return loopStates(c.up.Load(), a.p.mapIDs, a.world.LoopMetrics(), r.clk.Now().UnixMilli())
	})
	c.player, err = a.playerMux()
	return err
}

// start runs the core's world loops and GM session sweeper.
func (c *rangeCore) start(ctx context.Context) {
	wctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	c.stopW = cancel
	c.up.Store(true)
	go func() {
		c.runErr = c.a.world.Run(wctx)
		c.up.Store(false)
		close(c.done)
	}()
	go c.a.gm.Run(wctx, gmSweepInterval)
}

// stop disconnects the characters in the world (each leaves its range),
// then stops the loops.
func (c *rangeCore) stop(ctx context.Context) error {
	c.a.health.setDraining()
	err := drain(ctx, c.a.tracked, c.a.gateway, shutdownGrace)
	c.stopW()
	<-c.done
	if c.runErr != nil && !errors.Is(c.runErr, context.Canceled) {
		err = errors.Join(err, fmt.Errorf("world: %w", c.runErr))
	}
	return err
}

// rangeSessions puts every character that enters the world into its own
// private range (P1-A19 OpenRange) next to a dummy.
type rangeSessions struct {
	*trackedSessions
	enter func(context.Context, port.CharacterID) error
	log   log.Logger
}

var _ gateway.WorldSessions = rangeSessions{}

// Join joins as usual, then moves the character into its range; the
// gateway holds the range snapshot (MAP_CHANGE) behind the join snapshot.
func (s rangeSessions) Join(ctx context.Context, req port.JoinRequest) (port.JoinResult, error) {
	res, err := s.trackedSessions.Join(ctx, req)
	if err == nil {
		if e := s.enter(ctx, req.Character); e != nil {
			s.log.Warn(ctx, "range.enter.failed", slog.Int64("character_id", int64(req.Character)),
				slog.String("error", e.Error()))
		}
	}
	return res, err
}

// enterRange opens (or touches) the character's range, places its dummy
// once and teleports the character in. Each character has its own GM
// session, so its own range (TR-01).
func (c *rangeCore) enterRange(ctx context.Context, ch port.CharacterID) error {
	by := port.GMCaller{SessionID: rangeGMPrefix + strconv.FormatInt(int64(ch), 10), Operator: rangeNodeID}
	or, err := c.a.world.OpenRange(ctx, by, &pb.OpenRangeRequest{})
	if err != nil {
		return fmt.Errorf("open range: %w", err)
	}
	id := or.GetMapInstanceId()
	at, err := c.rangeLanding()
	if err != nil {
		return err
	}
	if err := c.ensureDummy(ctx, by, id, at); err != nil {
		return err
	}
	_, err = c.a.world.Teleport(ctx, by, &pb.TeleportRequest{
		Target:        &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: strconv.FormatInt(int64(ch), 10)}},
		MapInstanceId: id, Position: &pb.Vec2{XMm: at.GetXMm(), YMm: at.GetYMm()}})
	if err != nil {
		return fmt.Errorf("teleport into %s: %w", id, err)
	}
	return nil
}

// rangeLanding is the default range field's first spawn point.
func (c *rangeCore) rangeLanding() (*pb.Vec2, error) {
	field, ok := c.a.p.rangeFields[string(world.DefaultRangeMap)]
	if !ok {
		return nil, fmt.Errorf("test range field %s not loaded (data/maps/%s)", world.DefaultRangeMap, world.DefaultRangeMap)
	}
	sps := field.SpawnPoints()
	if len(sps) == 0 {
		return nil, fmt.Errorf("test range field %s has no spawn point", world.DefaultRangeMap)
	}
	return &pb.Vec2{XMm: int32(sps[0].Center.X), YMm: int32(sps[0].Center.Y)}, nil
}

func (c *rangeCore) ensureDummy(ctx context.Context, by port.GMCaller, instance string, at *pb.Vec2) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dummies[instance] {
		return nil
	}
	if _, err := c.a.world.PlaceDummy(ctx, by, &pb.PlaceDummyRequest{MapInstanceId: instance,
		Position: &pb.Vec2{XMm: at.GetXMm() + rangeDummyDX, YMm: at.GetYMm()}, HpMax: rangeDummyHP}); err != nil {
		return fmt.Errorf("place dummy in %s: %w", instance, err)
	}
	c.dummies[instance] = true
	return nil
}
