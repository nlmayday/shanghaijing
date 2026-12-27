package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ch1Output is what shj-bot chapter1 writes (also rewritten every minute
// while it runs, so a long run can be followed).
type ch1Output struct {
	StartedAt   string        `json:"started_at"`
	ServerBuild string        `json:"server_build"`
	ConfigHash  string        `json:"config_hash"`
	Account     string        `json:"account"`
	Character   string        `json:"character_id"`
	Class       string        `json:"class"`
	Finished    bool          `json:"finished"`
	TotalS      float64       `json:"total_s"`
	Node        uint32        `json:"node"`
	Stalls      []ch1Stall    `json:"stalls"`
	Phases      []*ch1Phase   `json:"phases"`
	Counters    summary       `json:"counters"`
	Table       string        `json:"table_md"`
	Exit        string        `json:"exit,omitempty"`
	Elapsed     time.Duration `json:"elapsed_ns"`
	// Interruptions are maintenance restarts the run waited out.
	Interruptions []time.Duration `json:"interruptions_ns,omitempty"`
	// RestBelowPct and ResumeAtPct are the heal thresholds the run used.
	RestBelowPct int `json:"rest_below_pct"`
	ResumeAtPct  int `json:"resume_at_pct"`
	// KillTimes is the mean and median time from the first damage to the
	// kill per monster template; Deaths lists the damage sources in the
	// last seconds before each death; DeathSources totals them per stage.
	KillTimes    []ch1KillTime   `json:"kill_times,omitempty"`
	Deaths       []ch1DeathInfo  `json:"death_details,omitempty"`
	DeathSources []ch1StageTotal `json:"death_sources,omitempty"`
	// KillSplits attribute the kill times (chase, away, attackers); Rest
	// counts rests, their interruptions and potions.
	KillSplits []ch1KillSplit `json:"kill_splits,omitempty"`
	Rest       ch1RestStats   `json:"rest"`
	// Policy is the healing policy the run used.
	Policy ch1Policy `json:"policy"`
	// SideQuests are the side quests done at the realm gates (accept,
	// completion, gate time, rewards); GateFill compares each gate's
	// waiting with the side quest time inside it.
	SideQuests []ch1SideRow  `json:"side_quests,omitempty"`
	GateFill   []ch1GateFill `json:"gate_fill,omitempty"`
}

type ch1Flags struct {
	common
	out, mdOut  string
	max, stall  time.Duration
	verbose     bool
	accountName string
	// restBelow and resumeAt are HP shares in percent: rest below the
	// first, resume at the second.
	restBelow, resumeAt int
	// potionBelow: drink below this HP share; potionFirst: drink instead
	// of resting while a potion is ready; potionStock: restock target.
	potionBelow, potionStock int
	potionFirst              bool
}

// policy is the healing policy the flags select.
func (f *ch1Flags) policy() ch1Policy {
	return ch1Policy{PotionBelowPct: f.potionBelow, PotionFirst: f.potionFirst, RestBelowPct: f.restBelow, ResumeAtPct: f.resumeAt, PotionStock: f.potionStock}
}

// validate checks the chapter flags (on top of the common ones).
func (f *ch1Flags) validate() error {
	if err := f.check(); err != nil {
		return err
	}
	if f.restBelow < 1 || f.restBelow > 99 {
		return fmt.Errorf("-rest-below-pct 要在 1–99 之间，现在是 %d", f.restBelow)
	}
	if f.resumeAt < f.restBelow || f.resumeAt > 100 {
		return fmt.Errorf("-resume-at-pct 要在 -rest-below-pct（%d）到 100 之间，现在是 %d", f.restBelow, f.resumeAt)
	}
	if f.potionBelow < 1 || f.potionBelow > 100 {
		return fmt.Errorf("-potion-below-pct 要在 1–100 之间，现在是 %d", f.potionBelow)
	}
	if f.potionStock < 1 {
		return fmt.Errorf("-potion-stock 至少 1，现在是 %d", f.potionStock)
	}
	return nil
}

// newCh1FlagSet binds every chapter1 flag to f.
func newCh1FlagSet(f *ch1Flags, errOut io.Writer, getenv func(string) string) *flag.FlagSet {
	fs := flag.NewFlagSet("chapter1", flag.ContinueOnError)
	fs.SetOutput(errOut)
	f.bind(fs, getenv)
	fs.StringVar(&f.out, "out", "", "结果 JSON（运行中每分钟重写）")
	fs.StringVar(&f.mdOut, "md", "", "每任务表格（Markdown）写到这里")
	fs.DurationVar(&f.max, "max", 3*time.Hour, "整次运行的墙钟上限")
	fs.DurationVar(&f.stall, "stall", 15*time.Minute, "这么久没有任何进展就停下并报告卡点")
	fs.StringVar(&f.accountName, "account", "", "用账号池里的这个账号（默认第一个还有空角色位的）")
	fs.BoolVar(&f.verbose, "v", false, "调试日志")
	fs.IntVar(&f.restBelow, "rest-below-pct", defaultRestBelowPct, "血量低于这个百分比时，打完手上这只就站着等脱战回血")
	fs.IntVar(&f.resumeAt, "resume-at-pct", defaultResumeAtPct, "回血到这个百分比再继续")
	fs.IntVar(&f.potionBelow, "potion-below-pct", potionBelowPct, "血量低于这个百分比且药的冷却好了就喝药")
	fs.BoolVar(&f.potionFirst, "potion-first", false, "血量低于休息线时，有药且冷却好了先喝药，没药或冷却中才休息")
	fs.IntVar(&f.potionStock, "potion-stock", potionStock, "药铺补货补到这么多瓶（少于 2 瓶时去买）")
	return fs
}

func cmdChapter1(args []string, out, errOut io.Writer, getenv func(string) string) int {
	var f ch1Flags
	fs := newCh1FlagSet(&f, errOut, getenv)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := f.validate(); err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	level := slog.LevelInfo
	if f.verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(errOut, &slog.HandlerOptions{Level: level}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	o, err := runChapter1(ctx, f, log)
	if werr := writeJSON(f.out, out, o); werr != nil {
		fmt.Fprintln(errOut, werr)
	}
	if f.mdOut != "" {
		_ = os.WriteFile(f.mdOut, []byte(o.Table), 0o644)
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

// runChapter1 makes a fresh character and plays it through the chain.
func runChapter1(ctx context.Context, f ch1Flags, log *slog.Logger) (ch1Output, error) {
	o := ch1Output{StartedAt: time.Now().UTC().Format(time.RFC3339)}
	e, err := loadEnv(f.data, f.mapID)
	if err != nil {
		return o, err
	}
	d, err := loadCh1Data(f.data, e.nv.m)
	if err != nil {
		return o, err
	}
	h := fetchHealth(ctx, f.base)
	o.ServerBuild, o.ConfigHash = h.Build, h.ConfigHash
	p, err := loadPool(f.accounts)
	if err != nil {
		return o, err
	}
	st := newStats()
	c := newCh1State()
	s, err := freshCharacter(ctx, f, p, st, c.apply, log)
	if err != nil {
		return o, err
	}
	defer s.closeConn()
	o.Account, o.Character, o.Class = s.acct.Name, s.charID, s.st.classID
	log.Info("新角色进入世界", "account", s.acct.Name, "class", s.st.classID, "map", s.st.mapID, "pos", ptM(s.st.pos))
	ctx, cancel := context.WithTimeout(ctx, f.max)
	defer cancel()
	start := time.Now()
	rec := newCh1Recorder(start)
	b := newCh1Bot(e, d, s, c, rec, log, start)
	b.br.basicInterval = e.basicInterval[s.st.classID]
	b.restBelow, b.restUntil = int64(f.restBelow), int64(f.resumeAt)
	b.potionBelow, b.potionStock, b.potionFirst = int64(f.potionBelow), int64(f.potionStock), f.potionFirst
	o.RestBelowPct, o.ResumeAtPct, o.Policy = f.restBelow, f.resumeAt, f.policy()
	finish := func(exit string) ch1Output {
		o.Finished = b.done[d.final]
		o.Elapsed = time.Since(start)
		o.TotalS = o.Elapsed.Seconds()
		o.Node, o.Phases, o.Counters, o.Exit = c.node, rec.phases, st.summary(), exit
		o.Interruptions = b.interruptions
		fillCh1Report(&o, rec, d, f.policy())
		if b.stalled != nil {
			o.Stalls = append(o.Stalls, *b.stalled)
		}
		return o
	}
	err = playChapter(ctx, e, s, b, f, func() { _ = writeJSON(f.out, io.Discard, finish("running")) })
	if err != nil {
		return finish(err.Error()), err
	}
	return finish(""), nil
}

// fillCh1Report writes the recorder's tables and sections into o (o.Elapsed
// already set).
func fillCh1Report(o *ch1Output, rec *ch1Recorder, d *ch1Data, p ch1Policy) {
	chain := chainIDs(d)
	o.Table = ch1TableHeader(p) + rec.restMarkdown(d.potion != nil, o.Elapsed) + rec.markdown(chain, time.Now()) + rec.extraMarkdown() +
		rec.sideMarkdown(chain, time.Now())
	o.SideQuests, o.GateFill = rec.sideRows(), rec.gateFill(chain)
	o.KillTimes, o.Deaths, o.DeathSources = rec.killTimes(), rec.deathReports(), rec.deathSourceTotals()
	o.KillSplits, o.Rest = rec.killSplits(), rec.rest
	o.Rest.RestSharePct = restSharePct(o.Rest.RestTime, o.Elapsed)
}

func chainIDs(d *ch1Data) []string {
	var ids []string
	for _, q := range d.chain {
		ids = append(ids, q.id)
	}
	return ids
}

var errStalled = errors.New("卡住")

// playChapter runs the think loop until the chain is done, the run stalls,
// or ctx ends; a dropped connection is resumed as the client does.
func playChapter(ctx context.Context, e *env, s *session, b *ch1Bot, f ch1Flags, checkpoint func()) error {
	t := time.NewTicker(thinkEvery)
	defer t.Stop()
	save := time.NewTicker(time.Minute)
	defer save.Stop()
	seen := len(s.corrections)
	for {
		select {
		case <-ctx.Done():
			b.stalled = b.stall(time.Now(), "到达运行时长上限")
			return fmt.Errorf("时间到：%w", ctx.Err())
		case m := <-s.c.in:
			s.handle(m)
		case <-save.C:
			checkpoint()
		case <-s.c.closed:
			s.drain()
			if err := rejoin(ctx, e, s, b); err != nil {
				return err
			}
			b.br.mv.moving = false
			seen = len(s.corrections)
		case now := <-t.C:
			if len(s.corrections) != seen {
				seen = len(s.corrections)
				b.br.correct(s, now)
			}
			if b.c.mapChange != "" && b.c.mapChange != f.mapID {
				b.stalled = b.stall(now, "换到了别的地图 "+b.c.mapChange)
				return errStalled
			}
			if b.think(now) {
				return nil
			}
			if b.stuckFor(now) > f.stall {
				b.stalled = b.stall(now, fmt.Sprintf("%v 没有进展", f.stall))
				return errStalled
			}
		}
	}
}

// Maintenance relogin (test-tool values): a deploy restarts the server
// with MAINTENANCE; the player logs in again once it is back.
const (
	relogGap = 15 * time.Second
	relogMax = 20 * time.Minute
)

// rejoin brings the character back after a lost connection: the client's
// resume for an ordinary drop, a fresh login after a maintenance restart
// (recorded as an interruption).
func rejoin(ctx context.Context, e *env, s *session, b *ch1Bot) error {
	b.br.mv.moving = false
	if s.disconnected != pb.ErrorCode_ERROR_CODE_MAINTENANCE {
		if s.takenOver || noReconnect(s.disconnected) {
			return fmt.Errorf("断开（%s）", codeName(s.disconnected))
		}
		if err := reconnect(ctx, e, s); err != nil {
			return fmt.Errorf("重连失败：%w", err)
		}
		return nil
	}
	start := time.Now()
	b.log.Warn("服务器维护断开，等待后重新登录")
	for time.Since(start) < relogMax {
		sleepCtx(ctx, relogGap)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.login(ctx); err != nil {
			continue
		}
		if err := s.connect(ctx, false); err != nil {
			continue
		}
		b.interruptions = append(b.interruptions, time.Since(start))
		b.progAt = time.Now() // the downtime is not a stall
		b.log.Info("重新登录成功", "down", time.Since(start).Round(time.Second))
		return nil
	}
	return fmt.Errorf("维护后 %v 内没能重新登录", relogMax)
}

// freshCharacter logs into a pool account with a free character slot,
// creates a new character there and enters the world with it.
// Every skipped account logs one line with its reason (总指挥 2026-12-27);
// this runs once per bot start, so the lines are bounded by the pool size.
func freshCharacter(ctx context.Context, f ch1Flags, p *pool, st *stats, onFrame func(inbound), log *slog.Logger) (*session, error) {
	cfg := sessionConfig{base: f.base, build: f.build}
	for i, a := range p.Accounts {
		if f.accountName != "" && a.Name != f.accountName {
			continue
		}
		s := newSession(cfg, a, st)
		s.onFrame = onFrame
		if err := s.login(ctx); err != nil {
			log.Warn("跳过账号：登录失败", "account", a.Name, "err", err)
			continue
		}
		list, err := s.api.listCharacters(ctx, s.token)
		if err != nil {
			log.Warn("跳过账号：拉角色列表失败", "account", a.Name, "err", err)
			continue
		}
		if why := slotSkipReason(list); why != "" {
			log.Warn("跳过账号："+why, "account", a.Name)
			continue
		}
		if err := s.createFresh(ctx, list.GetOpenClassIds()[0], uint64(time.Now().UnixNano())+uint64(i)); err != nil {
			return nil, fmt.Errorf("建角：%w", err)
		}
		if err := s.connect(ctx, false); err != nil {
			return nil, fmt.Errorf("进入世界：%w", err)
		}
		return s, nil
	}
	return nil, errors.New("账号池里没有能登录且有空角色位的账号")
}

// slotSkipReason says why list cannot take a fresh character, or "" when it can.
func slotSkipReason(list *pb.ListCharactersResponse) string {
	if n, slots := uint32(len(list.GetCharacters())), list.GetSlotCount(); n >= slots {
		return fmt.Sprintf("角色位已满 %d/%d", n, slots)
	}
	if len(list.GetOpenClassIds()) == 0 {
		return "没有开放的职业"
	}
	return ""
}

func (s *session) createFresh(ctx context.Context, class string, seed uint64) error {
	for attempt := uint64(0); attempt < 8; attempt++ {
		ch, err := s.api.createCharacter(ctx, s.token, requestID(), characterName(seed+attempt*104729), class)
		if errCode(err) == pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN {
			continue
		}
		if err != nil {
			return err
		}
		s.charID = ch.GetCharacterId()
		return nil
	}
	return errors.New("角色名连续重名")
}
