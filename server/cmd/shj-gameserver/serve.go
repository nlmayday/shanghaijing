package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
	"github.com/nlmayday/shanghaijing/server/internal/api"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Routes of the player listener. The client takes the WebSocket path from
// SelectCharacterResponse.gateway_path; until the account interface fills
// it, an upgrade request on "/" reaches the gateway too.
const (
	gatewayPath = "/ws"
	healthPath  = "/healthz"
)

// addrs are the bound listener addresses (tests listen on port 0).
type addrs struct{ game, gm net.Addr }

// serve assembles the process on the opened stores and serves until ctx
// ends, then shuts down: stop accepting, drain the world, stop the loops,
// flush telemetry.
func serve(ctx context.Context, p *prepared, st stores, logger log.Logger, ready func(addrs)) error {
	a, err := assemble(p, st, logger)
	if err != nil {
		return err
	}
	defer func() { _ = a.sink.Close() }()
	var worldUp atomic.Bool
	a.health = newHealth(buildinfo.Get().Commit, p.configHash, func() []mapState {
		return loopStates(worldUp.Load(), p.mapIDs, a.world.LoopMetrics(), a.clk.Now().UnixMilli())
	})
	playerMux, err := a.playerMux()
	if err != nil {
		return err
	}
	gameLn, err := net.Listen("tcp", p.s.gameAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", p.s.gameAddr, err)
	}
	gmLn, err := gmapi.Listen(p.s.gmAddr)
	if err != nil {
		_ = gameLn.Close()
		return err
	}
	return a.run(ctx, &worldUp, servers{
		game: &http.Server{Handler: playerMux, ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout}, gameLn: gameLn,
		gm: &http.Server{Handler: a.gm, ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout}, gmLn: gmLn,
	}, ready)
}

func (a *app) playerMux() (*http.ServeMux, error) {
	ingest, err := telemetry.NewIngestHandler(a.sink, sessionVerifier{auth: a.account}, ingestLimits)
	if err != nil {
		return nil, err
	}
	var ip api.ClientIPFunc
	if len(a.p.s.trustedProxies) > 0 {
		ip = api.TrustedProxyIP(a.p.s.trustedProxies)
	}
	mux := http.NewServeMux()
	mux.Handle(api.AccountRoutePrefix, api.NewAccountServer(a.account, a.log, ip).
		WithPortal(portal{servers: a.p.servers, account: a.account, notices: a.notices}))
	mux.Handle(gatewayPath, a.gateway)
	mux.Handle(telemetry.IngestPath, ingest)
	mux.Handle(healthPath, a.health)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			a.gateway.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
	return mux, nil
}

// worldExit records the end of the world's Run.
type worldExit struct {
	done chan struct{}
	err  error
}

// servers are the two HTTP listeners.
type servers struct {
	game, gm     *http.Server
	gameLn, gmLn net.Listener
}

func (a *app) run(ctx context.Context, worldUp *atomic.Bool, s servers, ready func(addrs)) error {
	worldCtx, stopWorld := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWorld()
	w := &worldExit{done: make(chan struct{})}
	worldUp.Store(true)
	go func() {
		w.err = a.world.Run(worldCtx)
		worldUp.Store(false)
		close(w.done)
	}()
	go a.gm.Run(worldCtx, gmSweepInterval)
	go a.assets.cleaner.Run(worldCtx)
	go a.account.RunPurge(worldCtx) // P2-B16: end of the recycle period
	go a.assets.buyback.Run(worldCtx)
	a.assets.deliver.Start(worldCtx) // P2-B14: quests without a submit NPC delivered on completion
	go a.assets.pool.Run(worldCtx)
	errs := make(chan error, 2)
	go func() { errs <- s.game.Serve(s.gameLn) }()
	go func() { errs <- s.gm.Serve(s.gmLn) }()
	a.log.Info(ctx, "gameserver.listening", slog.String("game_addr", s.gameLn.Addr().String()),
		slog.String("gm_addr", s.gmLn.Addr().String()), slog.Int("maps", len(a.p.mapIDs)))
	if ready != nil {
		ready(addrs{game: s.gameLn.Addr(), gm: s.gmLn.Addr()})
	}
	var cause error
	select {
	case <-ctx.Done():
	case err := <-errs:
		cause = fmt.Errorf("serve: %w", err)
	case <-w.done:
		cause = fmt.Errorf("world stopped: %w", w.err)
	}
	return errors.Join(cause, a.shutdown(ctx, s, stopWorld, w))
}

// shutdown stops new connections, closes the ones in the world so every
// character leaves and is saved, then stops the loops and flushes.
func (a *app) shutdown(ctx context.Context, s servers, stopWorld context.CancelFunc, w *worldExit) error {
	bg := context.WithoutCancel(ctx)
	a.health.setDraining()
	a.log.Info(bg, "gameserver.draining", slog.Int("online", a.tracked.online()))
	phase, cancel := context.WithTimeout(bg, shutdownGrace)
	defer cancel()
	var errs []error
	if err := s.game.Shutdown(phase); err != nil {
		errs = append(errs, fmt.Errorf("player listener: %w", err))
	}
	if err := drain(bg, a.tracked, a.gateway, shutdownGrace); err != nil {
		errs = append(errs, err)
	}
	stopWorld()
	<-w.done
	if w.err != nil && !errors.Is(w.err, context.Canceled) {
		errs = append(errs, fmt.Errorf("world: %w", w.err))
	}
	if err := s.gm.Shutdown(phase); err != nil {
		errs = append(errs, fmt.Errorf("gm listener: %w", err))
	}
	if err := a.sink.Flush(phase); err != nil {
		errs = append(errs, fmt.Errorf("telemetry flush: %w", err))
	}
	am := a.assets.pool.Metrics()
	a.log.Info(bg, "gameserver.stopped", slog.Int64("saved", a.world.Metrics().Saved),
		slog.Int64("save_failures", a.world.Metrics().SaveFailures), slog.Int64("asset_tx", am.Transactions),
		slog.Int64("asset_tx_max_ms", am.TxMaxNanos/int64(time.Millisecond)),
		slog.Int64("asset_unknown", am.Results[pb.AssetResult_ASSET_RESULT_UNKNOWN]),
		slog.Int64("asset_failed", am.Results[pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE]+am.Results[pb.AssetResult_ASSET_RESULT_FAILED_FINAL]),
		slog.Int64("asset_queue_full", am.QueueFull))
	return errors.Join(errs...)
}
