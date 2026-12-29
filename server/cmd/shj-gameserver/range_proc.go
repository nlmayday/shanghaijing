//go:build shjrange

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/persist/memstore"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// rangeProc is the local range process (P1-D15): one memory store, one
// telemetry sink and the current core, swapped by a configuration reload.
type rangeProc struct {
	s    settings
	log  log.Logger
	clk  clock.Clock
	ids  id.Generator
	mem  *memstore.Store
	sink *telemetry.Sink
	hash atomic.Pointer[string]
	core atomic.Pointer[rangeCore]
	// reload serialises reloads; login is the auto-created test account.
	reload sync.Mutex
	login  rangeLogin
	// progress is the growth reader of every core (range_progress.go).
	progress *rangeProgress
}

func newRangeProc(ctx context.Context, s settings, logger log.Logger) (*rangeProc, error) {
	p, err := prepare(ctx, s, logger)
	if err != nil {
		return nil, err
	}
	r := &rangeProc{s: s, log: logger, clk: clock.System{}, progress: newRangeProgress()}
	r.hash.Store(&p.configHash)
	if r.ids, err = id.NewSnowflake(r.clk, s.idNode, id.DefaultEpoch); err != nil {
		return nil, err
	}
	r.mem = memstore.New(r.clk)
	if r.sink, err = r.newSink(); err != nil {
		return nil, err
	}
	core, err := r.build(p)
	if err != nil {
		_ = r.sink.Close()
		return nil, err
	}
	if r.login, err = provision(ctx, core.a.account, s.getenv); err != nil {
		_ = r.sink.Close()
		return nil, fmt.Errorf("建本机试验场测试角色失败（%s=%q）：%w", envRangeClass, orDefault(s.getenv(envRangeClass), defaultRangeClass), err)
	}
	r.core.Store(core)
	return r, nil
}

func (r *rangeProc) newSink() (*telemetry.Sink, error) {
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		return nil, err
	}
	return telemetry.NewSink(telemetry.SinkConfig{Dir: r.s.telemetryDir, Registry: reg, Clock: r.clk, IDs: r.ids,
		Log: r.log, Environment: string(r.s.env), ServerID: r.s.nodeID, RegionID: r.s.regionID,
		Build: buildinfo.Get().Commit, ConfigHash: func() string { return *r.hash.Load() }, AnonKey: r.s.anonKey,
		TelemetryQueue: telemetryQueue, CriticalQueue: criticalQueue})
}

// serve listens on the loopback addresses and runs until ctx ends.
func (r *rangeProc) serve(ctx context.Context, ready func(addrs)) error {
	defer func() { _ = r.sink.Close() }()
	r.core.Load().start(ctx)
	gameLn, err := net.Listen("tcp", r.s.gameAddr)
	if err != nil {
		return errors.Join(setupError{fmt.Errorf("listen %s: %w", r.s.gameAddr, err)}, r.core.Load().stop(ctx))
	}
	gmLn, err := gmapi.Listen(r.s.gmAddr)
	if err != nil {
		_ = gameLn.Close()
		return errors.Join(setupError{err}, r.core.Load().stop(ctx))
	}
	game := &http.Server{Handler: r.playerHandler(), ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout}
	gm := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.core.Load().a.gm.ServeHTTP(w, q)
	}), ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout}
	errs := make(chan error, 2)
	go func() { errs <- game.Serve(gameLn) }()
	go func() { errs <- gm.Serve(gmLn) }()
	r.log.Info(ctx, "range.ready", slog.String("game_addr", gameLn.Addr().String()),
		slog.String("gm_addr", gmLn.Addr().String()), slog.String("account", r.login.name),
		slog.String("character_id", strconv.FormatInt(r.login.character, 10)), slog.String("enter", rangeEnterPath),
		slog.String("reload", rangeReloadPath))
	if ready != nil {
		ready(addrs{game: gameLn.Addr(), gm: gmLn.Addr()})
	}
	var cause error
	select {
	case <-ctx.Done():
	case err := <-errs:
		cause = fmt.Errorf("serve: %w", err)
	}
	return errors.Join(cause, r.shutdown(ctx, game, gm))
}

func (r *rangeProc) shutdown(ctx context.Context, game, gm *http.Server) error {
	bg := context.WithoutCancel(ctx)
	phase, cancel := context.WithTimeout(bg, shutdownGrace)
	defer cancel()
	var errs []error
	if err := game.Shutdown(phase); err != nil {
		errs = append(errs, fmt.Errorf("player listener: %w", err))
	}
	r.reload.Lock()
	defer r.reload.Unlock()
	if err := r.core.Load().stop(bg); err != nil {
		errs = append(errs, err)
	}
	if err := gm.Shutdown(phase); err != nil {
		errs = append(errs, fmt.Errorf("gm listener: %w", err))
	}
	if err := r.sink.Flush(phase); err != nil {
		errs = append(errs, fmt.Errorf("telemetry flush: %w", err))
	}
	r.log.Info(bg, "range.stopped")
	return errors.Join(errs...)
}
