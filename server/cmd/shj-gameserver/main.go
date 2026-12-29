// Command shj-gameserver is the game server (P1-D11): the account HTTP
// interface, the WebSocket gateway, the world runtime, client telemetry
// uploads and GET /healthz on the player listener (SHJ_GAME_ADDR), the GM
// debug interface on a separate loopback or private listener (SHJ_GM_ADDR).
//
//	shj-gameserver [serve]   assemble and serve until SIGINT / SIGTERM
//	shj-gameserver migrate   apply the database migrations and exit
//	shj-gameserver version   print the build stamp
//	shj-gameserver range     the local test range (make range, P1-D15): only
//	                         in the shjrange build, which runs nothing else
//
// Configuration comes from the environment only (.env.example lists the
// variables); a missing variable, an unsafe value or a configuration that
// fails validation stops the process with the reason before it listens.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "shj-gameserver:", err)
		os.Exit(exitCodeFor(err))
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	if rangeBuild && cmd != "range" && cmd != "version" {
		return errRangeOnly
	}
	switch cmd {
	case "range":
		return runRange(ctx, getenv, stderr)
	case "serve":
		if err := guardStorage(getenv); err != nil {
			return err
		}
		return runServe(ctx, getenv, stderr)
	case "migrate":
		return runMigrate(ctx, getenv, stderr)
	case "version":
		_, err := fmt.Fprintln(stderr, buildinfo.Get().String())
		return err
	}
	return fmt.Errorf("unknown command %q (serve, migrate, version, range)", cmd)
}

func discardLog() log.Logger { return log.Discard() }

func runServe(ctx context.Context, getenv func(string) string, stderr io.Writer) error {
	s, err := loadSettings(getenv)
	if err != nil {
		return err
	}
	info := buildinfo.Get()
	logger := log.New(stderr, slog.LevelInfo).With(slog.String("build", info.Commit), slog.String("node_id", s.nodeID),
		slog.String("environment", string(s.env)))
	p, err := prepare(ctx, s, logger)
	if err != nil {
		return err
	}
	logger = logger.With(log.ConfigHash(p.configHash), log.ConfigVersion(p.configVersion))
	logger.Info(ctx, "gameserver.config.loaded", slog.Any("maps", p.mapIDs), slog.Bool("gm_debug_disabled", p.gmDisabled))
	st, err := connect(ctx, s)
	if err != nil {
		return err
	}
	defer st.close()
	if err := requireMigrated(ctx, st); err != nil {
		return err
	}
	return serve(ctx, p, st, logger, nil)
}

// connect opens PostgreSQL and Redis; connection errors never echo the
// passwords (persist.Redact).
func connect(ctx context.Context, s settings) (stores, error) {
	pool, err := persist.OpenPostgres(ctx, s.databaseURL, "")
	if err != nil {
		return stores{}, err
	}
	rdb, err := persist.OpenRedis(ctx, s.redisURL)
	if err != nil {
		pool.Close()
		return stores{}, err
	}
	return stores{pool: pool, rdb: rdb, prefix: "shj:" + string(s.env) + ":"}, nil
}

func (st stores) close() {
	_ = st.rdb.Close()
	st.pool.Close()
}

// requireMigrated refuses to serve on a schema behind the binary's
// migrations: deployment runs "migrate" first and does not switch versions
// when it fails (P1-D12).
func requireMigrated(ctx context.Context, st stores) error {
	migs, err := persist.Embedded()
	if err != nil {
		return err
	}
	var applied int
	err = st.pool.QueryRow(ctx, "SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&applied)
	if err != nil {
		return fmt.Errorf("数据库没有执行迁移（先运行 shj-gameserver migrate）：%w", err)
	}
	if applied < len(migs) {
		return fmt.Errorf("数据库迁移落后：已执行到 %05d，程序需要 %05d（先运行 shj-gameserver migrate）", applied, len(migs))
	}
	return nil
}

func runMigrate(ctx context.Context, getenv func(string) string, stderr io.Writer) error {
	url := strings.TrimSpace(getenv(persist.EnvDatabaseURL))
	if url == "" {
		return errors.New("缺少必需的环境变量：" + persist.EnvDatabaseURL)
	}
	migs, err := persist.Embedded()
	if err != nil {
		return err
	}
	pool, err := persist.OpenPostgres(ctx, url, "")
	if err != nil {
		return err
	}
	defer pool.Close()
	n, err := persist.Migrate(ctx, pool, migs)
	if err != nil {
		return fmt.Errorf("migrate (applied %d before the failure): %w", n, err)
	}
	_, err = fmt.Fprintf(stderr, "shj-gameserver migrate: applied %d, schema at %05d\n", n, len(migs))
	return err
}
