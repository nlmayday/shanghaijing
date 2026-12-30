package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// Environment variables of the game server (.env.example lists them).
const (
	envEnvironment     = "SHJ_ENV"
	envAllowedOrigins  = "SHJ_ALLOWED_ORIGINS"
	envTelemetryKey    = "SHJ_TELEMETRY_ANON_KEY"
	envTelemetryDir    = "SHJ_TELEMETRY_DIR"
	envGameAddr        = "SHJ_GAME_ADDR"
	envGMAddr          = "SHJ_GM_ADDR"
	envConfigDir       = "SHJ_CONFIG_DIR"
	envSchemaDir       = "SHJ_SCHEMA_DIR"
	envMapsDir         = "SHJ_MAPS_DIR"
	envNodeID          = "SHJ_NODE_ID"
	envRegionID        = "SHJ_REGION_ID"
	envTrustedProxies  = "SHJ_TRUSTED_PROXIES"
	envHashConcurrency = "SHJ_HASH_CONCURRENCY"
	envIDNode          = "SHJ_ID_NODE"
)

// Defaults for the optional variables.
const (
	defaultNodeID       = "gs1"
	defaultTelemetryDir = "var/telemetry"
	defaultIDNode       = 1
	minAnonKeyBytes     = 16
)

// trustPrivate in SHJ_TRUSTED_PROXIES stands for privatePrefixes: the
// RFC 1918 ranges and IPv6 unique-local addresses a container network uses.
const trustPrivate = "private"

var privatePrefixes = []netip.Prefix{
	netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 0, 0, 0}), 8),
	netip.PrefixFrom(netip.AddrFrom4([4]byte{172, 16, 0, 0}), 12),
	netip.PrefixFrom(netip.AddrFrom4([4]byte{192, 168, 0, 0}), 16),
	netip.PrefixFrom(netip.AddrFrom16([16]byte{0xfc}), 7),
}

// settings is the validated process environment.
type settings struct {
	env             account.Environment
	databaseURL     string
	redisURL        string
	origins         []string
	gmKey           string
	gameAddr        string
	gmAddr          string
	configDir       string
	schemaDir       string
	mapsDir         string
	nodeID          string
	regionID        string
	telemetryDir    string
	anonKey         []byte
	trustedProxies  []netip.Prefix
	hashConcurrency int
	idNode          int
	getenv          func(string) string
}

// loadSettings reads the environment. Every missing required variable is
// named in one error; values that would weaken the deployment are refused.
func loadSettings(getenv func(string) string) (settings, error) {
	required := []string{envEnvironment, persist.EnvDatabaseURL, persist.EnvRedisURL, envAllowedOrigins,
		gmapi.EnvKey, envTelemetryKey, envGameAddr, envGMAddr, envConfigDir}
	var missing []string
	for _, k := range required {
		if strings.TrimSpace(getenv(k)) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return settings{}, fmt.Errorf("缺少必需的环境变量：%s", strings.Join(missing, ", "))
	}
	s := settings{
		databaseURL: getenv(persist.EnvDatabaseURL), redisURL: getenv(persist.EnvRedisURL),
		gameAddr: getenv(envGameAddr), gmAddr: getenv(envGMAddr), configDir: getenv(envConfigDir),
		schemaDir: getenv(envSchemaDir), mapsDir: getenv(envMapsDir), nodeID: orDefault(getenv(envNodeID), defaultNodeID),
		regionID: getenv(envRegionID), telemetryDir: orDefault(getenv(envTelemetryDir), defaultTelemetryDir),
		anonKey: []byte(getenv(envTelemetryKey)), getenv: getenv,
	}
	steps := []func(*settings, func(string) string) error{parseEnvironment, parseOrigins, parseKeys, parseAddrs, parseRuntime}
	for _, step := range steps {
		if err := step(&s, getenv); err != nil {
			return settings{}, err
		}
	}
	return withDataDirs(s), nil
}

// withDataDirs fills the schema and map directories next to the
// configuration directory and the region ID, when not set.
func withDataDirs(s settings) settings {
	root := filepath.Dir(filepath.Clean(s.configDir))
	s.schemaDir = orDefault(s.schemaDir, filepath.Join(root, "schema"))
	s.mapsDir = orDefault(s.mapsDir, filepath.Join(root, "maps"))
	s.regionID = orDefault(s.regionID, string(s.env))
	return s
}

func orDefault(v, d string) string {
	if strings.TrimSpace(v) == "" {
		return d
	}
	return strings.TrimSpace(v)
}

func parseEnvironment(s *settings, getenv func(string) string) error {
	env, err := account.ParseEnvironment(strings.TrimSpace(getenv(envEnvironment)))
	if err != nil {
		return fmt.Errorf("%s: %w", envEnvironment, err)
	}
	s.env = env
	return nil
}

// parseOrigins accepts exact scheme://host[:port] origins; a formal
// environment may not list localhost or loopback (P1-B03 assembly note ⑤).
func parseOrigins(s *settings, getenv func(string) string) error {
	for _, raw := range strings.Split(getenv(envAllowedOrigins), ",") {
		o := strings.TrimSuffix(strings.TrimSpace(raw), "/")
		if o == "" {
			continue
		}
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
			return fmt.Errorf("%s: %q 不是 scheme://host[:port] 形式的 Origin", envAllowedOrigins, o)
		}
		if s.env.Formal() && loopbackHost(u.Hostname()) {
			return fmt.Errorf("%s: 正式环境（%s）不得包含 localhost 或回环地址：%q", envAllowedOrigins, s.env, o)
		}
		s.origins = append(s.origins, o)
	}
	if len(s.origins) == 0 {
		return fmt.Errorf("%s: 没有有效的 Origin", envAllowedOrigins)
	}
	return nil
}

func loopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(h)
	return err == nil && ip.IsLoopback()
}

func parseKeys(s *settings, getenv func(string) string) error {
	key, err := gmapi.KeyFromEnv(getenv)
	if err != nil {
		return err
	}
	s.gmKey = key
	if len(s.anonKey) < minAnonKeyBytes {
		return fmt.Errorf("%s 至少 %d 字节", envTelemetryKey, minAnonKeyBytes)
	}
	return nil
}

func parseAddrs(s *settings, _ func(string) string) error {
	if _, _, err := net.SplitHostPort(s.gameAddr); err != nil {
		return fmt.Errorf("%s=%q 不是 host:port：%w", envGameAddr, s.gameAddr, err)
	}
	if err := gmapi.CheckListenAddr(s.gmAddr); err != nil {
		return fmt.Errorf("%s: %w", envGMAddr, err)
	}
	return nil
}

func parseRuntime(s *settings, getenv func(string) string) error {
	if strings.Contains(s.nodeID, ":") {
		return fmt.Errorf("%s=%q 不能含冒号", envNodeID, s.nodeID)
	}
	for _, raw := range strings.Split(getenv(envTrustedProxies), ",") {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		if raw == trustPrivate {
			s.trustedProxies = append(s.trustedProxies, privatePrefixes...)
			continue
		}
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", envTrustedProxies, err)
		}
		s.trustedProxies = append(s.trustedProxies, p)
	}
	s.idNode = defaultIDNode
	if raw := strings.TrimSpace(getenv(envIDNode)); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > id.MaxNode {
			return fmt.Errorf("%s 必须是 0..%d 的整数", envIDNode, id.MaxNode)
		}
		if n == id.MigrationNode {
			return fmt.Errorf("%s=%d 不能用：节点 %d 保留给迁移和回填（ISS-407④）: %w", envIDNode, n, id.MigrationNode,
				id.ErrReservedNode)
		}
		s.idNode = n
	}
	s.hashConcurrency = runtime.NumCPU()
	if raw := strings.TrimSpace(getenv(envHashConcurrency)); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return errors.New(envHashConcurrency + " 必须是正整数")
		}
		s.hashConcurrency = n
	}
	return nil
}
