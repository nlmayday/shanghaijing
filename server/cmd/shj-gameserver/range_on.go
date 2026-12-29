//go:build shjrange

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"runtime"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// rangeBuild is true in the local range build (make range, P1-D15).
const rangeBuild = true

// Defaults of the local range (engineering settings, not gameplay values).
const (
	defaultRangeGameAddr  = "127.0.0.1:18030"
	defaultRangeGMAddr    = "127.0.0.1:18040"
	defaultRangeOrigins   = "http://127.0.0.1:5173,http://localhost:5173,http://127.0.0.1:5174,http://localhost:5174"
	defaultRangeConfigDir = "data/config"
	defaultRangeTelemetry = "var/range/telemetry"
	rangeNodeID           = "range"
	// rangeKeyBytes is the length of the generated GM and telemetry keys.
	rangeKeyBytes = 24
)

func runRange(ctx context.Context, getenv func(string) string, stderr io.Writer) error {
	return startRange(ctx, getenv, stderr, nil)
}

// rangeEnv hides the store URLs from everything the range assembles: the
// range never reads them, even when the shell exports them.
func hideStores(getenv func(string) string) func(string) string {
	return func(k string) string {
		if k == persist.EnvDatabaseURL || k == persist.EnvRedisURL {
			return ""
		}
		return getenv(k)
	}
}

// loadRangeSettings builds the process settings of the range: this machine
// only, a development environment, generated keys, no store URLs.
func loadRangeSettings(getenv func(string) string) (settings, error) {
	switch env := strings.TrimSpace(getenv(envEnvironment)); env {
	case "", string(account.EnvDev):
	default:
		return settings{}, fmt.Errorf("%s=%q：本机试验场只按 dev 运行", envEnvironment, env)
	}
	s := settings{env: account.EnvDev, getenv: getenv, nodeID: rangeNodeID, hashConcurrency: runtime.NumCPU(),
		gameAddr:  orDefault(getenv(envGameAddr), defaultRangeGameAddr),
		gmAddr:    orDefault(getenv(envGMAddr), defaultRangeGMAddr),
		configDir: orDefault(getenv(envConfigDir), defaultRangeConfigDir), schemaDir: getenv(envSchemaDir),
		mapsDir: getenv(envMapsDir), telemetryDir: orDefault(getenv(envTelemetryDir), defaultRangeTelemetry)}
	for name, addr := range map[string]string{envGameAddr: s.gameAddr, envGMAddr: s.gmAddr} {
		if err := loopbackOnly(addr); err != nil {
			return settings{}, fmt.Errorf("%s: %w", name, err)
		}
	}
	origins := func(k string) string {
		if k == envAllowedOrigins {
			return orDefault(getenv(k), defaultRangeOrigins)
		}
		return getenv(k)
	}
	if err := parseOrigins(&s, origins); err != nil {
		return settings{}, err
	}
	var err error
	if s.gmKey, err = keyOr(getenv(envGMKey)); err != nil {
		return settings{}, err
	}
	key, err := keyOr(getenv(envTelemetryKey))
	s.anonKey = []byte(key)
	return withDataDirs(s), err
}

// envGMKey is gmapi.EnvKey, read directly: the range generates one when
// it is not set.
const envGMKey = "SHJ_GM_KEY"

func keyOr(v string) (string, error) {
	if v = strings.TrimSpace(v); v != "" {
		return v, nil
	}
	b := make([]byte, rangeKeyBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate a range key: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// loopbackOnly accepts a loopback host:port: the range never listens
// beyond this machine.
func loopbackOnly(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%q 不是 host:port：%w", addr, err)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("本机试验场只监听回环地址，%q 不是", addr)
}

// startRange runs the local range until ctx ends; ready (tests) gets the
// bound addresses.
func startRange(ctx context.Context, getenv func(string) string, stderr io.Writer, ready func(addrs)) error {
	getenv = hideStores(getenv)
	s, err := loadRangeSettings(getenv)
	if err != nil {
		return setupError{err}
	}
	logger := log.New(stderr, slog.LevelInfo).With(slog.String("node_id", s.nodeID), slog.String("mode", "range"))
	r, err := newRangeProc(ctx, s, logger)
	if err != nil {
		return setupError{err}
	}
	return r.serve(ctx, ready)
}
