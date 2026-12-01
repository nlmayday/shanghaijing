package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

// common are the flags every networked subcommand takes.
type common struct {
	base, accounts, data, mapID, build string
}

func (c *common) bind(fs *flag.FlagSet, getenv func(string) string) {
	def := getenv("SHJ_BOT_BASE_URL")
	if def == "" && getenv("SHJ_DEV_HOST") != "" {
		def = "http://" + getenv("SHJ_DEV_HOST") + ":18020"
	}
	acc := getenv("SHJ_BOT_ACCOUNTS")
	if acc == "" {
		acc = "../var/bot/accounts.json"
	}
	fs.StringVar(&c.base, "base", def, "玩家站点地址（nginx 入口）")
	fs.StringVar(&c.accounts, "accounts", acc, "机器人账号池文件（不进 git）")
	fs.StringVar(&c.data, "data", "../data", "仓库 data 目录（配置、Schema、地图源）")
	fs.StringVar(&c.mapID, "map", "w01", "机器人活动的地图")
	fs.StringVar(&c.build, "build", "shj-bot", "握手里报的客户端构建标识")
}

func (c *common) check() error {
	if c.base == "" {
		return errors.New("没有目标站点：给 -base，或设置 SHJ_BOT_BASE_URL / SHJ_DEV_HOST")
	}
	return nil
}

// runOutput is what shj-bot run writes: per-bot and total measurements
// plus what the server said about itself (/healthz).
type runOutput struct {
	StartedAt   string      `json:"started_at"`
	DurationS   float64     `json:"duration_s"`
	Bots        int         `json:"bots"`
	Behavior    string      `json:"behavior"`
	MoveMode    string      `json:"move_mode"`
	ServerBuild string      `json:"server_build"`
	ConfigHash  string      `json:"config_hash"`
	MapHash     string      `json:"map_content_hash"`
	Abnormal    int         `json:"abnormal_exits"`
	Total       summary     `json:"total"`
	PerBot      []botResult `json:"per_bot"`
}

// runFlags are shj-bot run's flags.
type runFlags struct {
	common
	n                  int
	dur, latency       time.Duration
	behavior, moveMode string
	label, outFile     string
	register, verbose  bool
	lossBps            int
}

func parseRun(args []string, errOut io.Writer, getenv func(string) string) (runFlags, error) {
	var f runFlags
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(errOut)
	f.bind(fs, getenv)
	fs.IntVar(&f.n, "n", 1, "机器人数")
	fs.DurationVar(&f.dur, "duration", time.Minute, "运行时长")
	fs.StringVar(&f.behavior, "behavior", "hunt", "行为脚本：hunt（找最近的怪打）或 route（沿路线走）")
	fs.StringVar(&f.moveMode, "move", "path", "移动方式：path（点地，路径简化与分段）或 direction（摇杆，走动中每 tick 重发方向）")
	fs.BoolVar(&f.register, "register", false, "账号池不够时注册新账号（受每 IP 每小时注册上限约束）")
	fs.StringVar(&f.label, "label", "", "新注册账号名里的批次标记（4 位小写字母数字，默认随机）")
	fs.StringVar(&f.outFile, "out", "", "结果 JSON 写到这里（默认标准输出）")
	fs.DurationVar(&f.latency, "netem-latency", 0, "上行注入的单程延迟（弱网）")
	fs.IntVar(&f.lossBps, "netem-loss-bps", 0, "上行丢包率（万分比；丢的包一个往返后重传）")
	fs.BoolVar(&f.verbose, "v", false, "调试日志")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	if err := f.check(); err != nil {
		return f, err
	}
	if f.behavior != "hunt" && f.behavior != "route" {
		return f, errors.New("-behavior 只能是 hunt 或 route")
	}
	if f.moveMode != "path" && f.moveMode != "direction" {
		return f, errors.New("-move 只能是 path 或 direction")
	}
	return f, nil
}

func cmdRun(args []string, out, errOut io.Writer, getenv func(string) string) int {
	f, err := parseRun(args, errOut, getenv)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	level := slog.LevelInfo
	if f.verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(errOut, &slog.HandlerOptions{Level: level}))
	e, err := loadEnv(f.data, f.mapID)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	p, err := loadPool(f.accounts)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	specs, err := plan(p, f.n, f.register, labelOr(f.label), f.behavior, f.moveMode == "direction")
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	o, abnormal := execute(ctx, e, f, specs, p, log)
	if err := writeJSON(f.outFile, out, o); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if abnormal > 0 {
		fmt.Fprintf(errOut, "%d 个机器人异常退出\n", abnormal)
		return 1
	}
	return 0
}

// execute runs the bots and builds the output.
func execute(ctx context.Context, e *env, f runFlags, specs []botSpec, p *pool, log *slog.Logger) (runOutput, int) {
	h := fetchHealth(ctx, f.base)
	log.Info("server", "build", h.Build, "config_hash", h.ConfigHash)
	started := time.Now()
	cfg := sessionConfig{base: f.base, build: f.build, netemLatency: f.latency, netemLossBps: f.lossBps}
	results := run(ctx, e, runOptions{bots: specs, cfg: cfg, duration: f.dur, startGap: loginGap(e.authRate, len(specs))}, log)
	res := collect(results, p)
	if err := p.save(); err != nil {
		log.Error("save pool", "error", err)
	}
	return runOutput{StartedAt: started.UTC().Format(time.RFC3339), DurationS: time.Since(started).Seconds(), Bots: len(specs),
		Behavior: f.behavior, MoveMode: f.moveMode, ServerBuild: h.Build, ConfigHash: h.ConfigHash, MapHash: e.mapHash,
		Abnormal: res.abnormal, Total: res.total.summary(), PerBot: results}, res.abnormal
}

type collected struct {
	total    *stats
	abnormal int
}

// collect merges the bots' stats and records the accounts (with their
// characters) back into the pool.
func collect(results []botResult, p *pool) collected {
	c := collected{total: newStats()}
	for _, r := range results {
		if r.st != nil {
			c.total.merge(r.st)
		}
		if r.Exit != "" {
			c.abnormal++
		}
		if r.acct.Name != "" {
			p.add(r.acct)
		}
	}
	return c
}

func labelOr(l string) string {
	if l != "" {
		return l
	}
	return strings.ToLower(requestID()[:4])
}

// plan picks n accounts from the pool and, when allowed, new ones to
// register for the rest.
func plan(p *pool, n int, register bool, label, behavior string, direction bool) ([]botSpec, error) {
	accts := p.take(n, nil)
	spec := func(i int, a poolAccount, reg bool) botSpec {
		return botSpec{index: i, acct: a, register: reg, behavior: behavior, direction: direction, seed: uint64(i)*2654435761 + 1}
	}
	var specs []botSpec
	for i, a := range accts {
		specs = append(specs, spec(i, a, false))
	}
	for i := len(accts); i < n; i++ {
		if !register {
			return nil, fmt.Errorf("%w：要 %d 个，池里 %d 个（先 shj-bot provision，或加 -register）", errNoAccounts, n, len(accts))
		}
		a := poolAccount{Name: accountName(label, i), Password: newPassword()}
		p.add(a)
		specs = append(specs, spec(i, a, true))
	}
	if err := p.save(); err != nil { // passwords of accounts about to be registered are kept first
		return nil, err
	}
	return specs, nil
}

// health is the /healthz body (DEC-2026-117 fields only).
type health struct {
	Status     string `json:"status"`
	Build      string `json:"build"`
	ConfigHash string `json:"config_hash"`
}

func fetchHealth(ctx context.Context, base string) health {
	var h health
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/healthz", nil)
	if err != nil {
		return h
	}
	resp, err := (&http.Client{Timeout: httpTimeout}).Do(req)
	if err != nil {
		return h
	}
	defer resp.Body.Close()
	_ = json.NewDecoder(resp.Body).Decode(&h)
	return h
}

func writeJSON(file string, out io.Writer, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if file == "" {
		_, err = out.Write(b)
		return err
	}
	return os.WriteFile(file, b, 0o644)
}

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func cmdReport(args []string, out, errOut io.Writer) int {
	fmt.Fprintln(errOut, "report：P1-D13 实现")
	return 2
}
