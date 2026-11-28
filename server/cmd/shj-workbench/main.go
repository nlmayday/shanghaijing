// Command shj-workbench serves the numeric workbench calculation interface
// (P0-D15; proto/shj/v1/gm_calc.proto): POST /shj.v1.CalcService/<method>
// with protojson bodies, plus GET /healthz.
//
//	shj-workbench [-addr host:port] [-config dir] [-schema dir] [-quest-occupancy file]
//
// The listen address comes from -addr or SHJ_WORKBENCH_ADDR and has no
// default: without one the service refuses to start rather than listen on
// every interface (NFR-SEC-004). The configuration directory comes from
// -config or SHJ_CONFIG_DIR; the schema directory defaults to its sibling
// "schema". The snapshot is loaded and validated once at start; a snapshot
// that fails validation is still served so GetConfigStatus can show why.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/calc"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

const shutdownGrace = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stderr, nil); err != nil {
		fmt.Fprintln(os.Stderr, "shj-workbench:", err)
		os.Exit(1)
	}
}

type options struct {
	addr, configDir, schemaDir, occupancy string
}

func parseOptions(args []string, getenv func(string) string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet("shj-workbench", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o options
	fs.StringVar(&o.addr, "addr", getenv("SHJ_WORKBENCH_ADDR"), "listen address host:port (env SHJ_WORKBENCH_ADDR; required)")
	fs.StringVar(&o.configDir, "config", getenv("SHJ_CONFIG_DIR"), "data/config directory (env SHJ_CONFIG_DIR; required)")
	fs.StringVar(&o.schemaDir, "schema", getenv("SHJ_SCHEMA_DIR"), "data/schema directory (env SHJ_SCHEMA_DIR; default: sibling of -config)")
	fs.StringVar(&o.occupancy, "quest-occupancy", getenv("SHJ_QUEST_OCCUPANCY"), "quest content items for the reward ledger (env SHJ_QUEST_OCCUPANCY; default: the repository expectation file when present)")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	switch {
	case o.addr == "":
		return o, errors.New("没有配置监听地址：设置 SHJ_WORKBENCH_ADDR 或 -addr（不默认监听全部网卡）")
	case o.configDir == "":
		return o, errors.New("没有配置配置目录：设置 SHJ_CONFIG_DIR 或 -config")
	}
	if _, _, err := net.SplitHostPort(o.addr); err != nil {
		return o, fmt.Errorf("监听地址 %q 不是 host:port：%w", o.addr, err)
	}
	if o.schemaDir == "" {
		o.schemaDir = filepath.Join(filepath.Dir(filepath.Clean(o.configDir)), "schema")
	}
	return o, nil
}

// run serves until ctx ends; ready (if set) receives the bound address.
func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer, ready func(net.Addr)) error {
	o, err := parseOptions(args, getenv, stderr)
	if err != nil {
		return err
	}
	logger := log.New(stderr, slog.LevelInfo)
	reg, err := schema.Load(o.schemaDir)
	if err != nil {
		return fmt.Errorf("load schemas: %w", err)
	}
	clk := clock.System{}
	// The CFG-CHK validator registry (P0-D06, P0-D07) plugs into Validators
	// when it lands; overlays go through the same loader.
	loader := &gamedata.Loader{Schemas: reg, Clock: clk}
	envs := calc.LoadSnapshotEnvs(loader, o.configDir, bind.Bind, clk)
	base, _ := envs.Base()
	logStart(ctx, logger, base)
	occ, err := loadOccupancy(o)
	if err != nil {
		return err
	}
	if occ == nil {
		logger.Warn(ctx, "workbench.quest_occupancy.absent", slog.String("detail", "奖励总账的任务子账实际占用为 0"))
	}

	ln, err := net.Listen("tcp", o.addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", o.addr, err)
	}
	mux := http.NewServeMux()
	mux.Handle("/shj.v1.CalcService/", calc.New(calc.Config{Envs: envs, Clock: clk, Logger: logger, QuestOccupancy: occ}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	if ready != nil {
		ready(ln.Addr())
	}
	logger.Info(ctx, "workbench.listening", slog.String("addr", ln.Addr().String()))
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	select {
	case err := <-errCh:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shut, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shut); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func logStart(ctx context.Context, logger log.Logger, base *calc.Env) {
	attrs := []slog.Attr{slog.String("build", buildinfo.Get().String()), slog.String("rng", calc.RNGVersion())}
	if base.LoadErr != nil {
		logger.Warn(ctx, "workbench.config.rejected", append(attrs, slog.Int("issues", len(base.Issues)), slog.String("error", base.LoadErr.Error()))...)
		return
	}
	attrs = append(attrs, log.ConfigHash(base.Identity.ConfigHash), log.ConfigVersion(base.Identity.ConfigVersion))
	for _, p := range bind.Packages() {
		if err := base.Bundle.Err(p); err != nil {
			attrs = append(attrs, slog.String("unbound."+string(p), err.Error()))
		}
	}
	logger.Info(ctx, "workbench.config.loaded", attrs...)
}
