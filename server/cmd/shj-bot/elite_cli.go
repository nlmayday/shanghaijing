package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/botpolicy"
	"github.com/nlmayday/shanghaijing/server/cmd/internal/worldload"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// shj-bot elite: the P2-A10 dev host recheck. One test account (bot_a10_
// prefix, made with `shj-bot provision -label a10`) plays the sim's G1
// standard build (sim.G1RangeSetup) against the naturally spawned elite of
// a pool on the dev host's live map, with the local range recheck's bot
// policy (botpolicy), and reports each fight's time from the first hit to
// the kill. GM is used for test operations only: the test realm node, the
// G1 ruler as GM attribute sources, teleport and cooldown clearing. The
// GM key comes from SHJ_GM_KEY and is never printed.

type eliteFlags struct {
	common
	gmURL, out, accountPrefix, template, class string
	fights                                     int
	node, playerNode                           uint
	standX, standY                             float64
	eliteWait                                  time.Duration
}

// eliteOutput is what shj-bot elite writes.
type eliteOutput struct {
	StartedAt   string       `json:"started_at"`
	ServerBuild string       `json:"server_build"`
	ConfigHash  string       `json:"config_hash"`
	LocalHash   string       `json:"local_config_hash"`
	Account     string       `json:"account"`
	Manual      string       `json:"manual"`
	Bar         []string     `json:"bar"`
	Basic       string       `json:"basic"`
	ReachMM     int64        `json:"reach_mm"`
	PanelSame   int          `json:"panel_same"`
	PanelDiff   []string     `json:"panel_diff"`
	Fights      []eliteFight `json:"fights"`
	MedianS     float64      `json:"median_s"`
}

func cmdElite(args []string, out, errOut io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("elite", flag.ContinueOnError)
	fs.SetOutput(errOut)
	var f eliteFlags
	f.bind(fs, getenv)
	fs.StringVar(&f.gmURL, "gm-url", gmURLDefault(getenv), "GM 接口地址（默认开发机 18010）")
	fs.StringVar(&f.out, "out", "", "结果 JSON 文件（空则不写）")
	fs.StringVar(&f.accountPrefix, "account-prefix", "bot_a10_", "账号池里取用的测试账号前缀")
	fs.StringVar(&f.template, "template", "m104", "精英模板")
	fs.StringVar(&f.class, "class", "qmj", "门派（G1 标尺取其首功法）")
	fs.IntVar(&f.fights, "fights", 3, "场数")
	fs.UintVar(&f.node, "node", 2, "精英出生节点（只打这个节点的精英）")
	fs.UintVar(&f.playerNode, "player-node", 2, "玩家节点（GM 测试节点）")
	fs.Float64Var(&f.standX, "stand-x", 118, "等精英时站的点 x（米，精英视野外、仇恨半径外）")
	fs.Float64Var(&f.standY, "stand-y", 56, "等精英时站的点 y（米）")
	fs.DurationVar(&f.eliteWait, "elite-wait", 10*time.Minute, "每场最多等精英刷新多久")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := f.check(); err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	gm, err := newGMClient(f.gmURL, getenv("SHJ_GM_KEY"))
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	res, err := runElite(ctx, &f, gm, out)
	if f.out != "" && res != nil {
		if b, jerr := json.MarshalIndent(res, "", "  "); jerr == nil {
			_ = os.WriteFile(f.out, b, 0o600)
		}
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

// eliteRun is one recheck's connected state.
type eliteRun struct {
	f    *eliteFlags
	gm   *gmClient
	c    *eliteClient
	g    sim.G1Setup
	res  *eliteOutput
	out  io.Writer
	char string
}

func runElite(ctx context.Context, f *eliteFlags, gm *gmClient, out io.Writer) (*eliteOutput, error) {
	snap, err := worldload.Config(filepath.Join(f.data, "config"), filepath.Join(f.data, "schema"))
	if err != nil {
		return nil, err
	}
	e, err := sim.NewCombatEnv(snap, bind.Bind(snap))
	if err != nil {
		return nil, err
	}
	g, err := sim.G1RangeSetup(e, build.ClassID(f.class), build.Node(f.playerNode))
	if err != nil {
		return nil, err
	}
	r := &eliteRun{f: f, gm: gm, g: g, out: out, res: &eliteOutput{StartedAt: time.Now().Format(time.RFC3339), LocalHash: snap.Hash(), Manual: string(g.Manual)}}
	for _, s := range g.Bar {
		r.res.Bar = append(r.res.Bar, string(s))
	}
	if err := r.connect(ctx); err != nil {
		return r.res, err
	}
	if err := r.loadout(ctx); err != nil {
		return r.res, err
	}
	return r.res, r.fights(ctx)
}

// connect logs the pool's test account in, sets its test realm node and
// enters the world.
func (r *eliteRun) connect(ctx context.Context) error {
	p, err := loadPool(r.f.accounts)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(p.Accounts, func(a poolAccount) bool { return strings.HasPrefix(a.Name, r.f.accountPrefix) })
	if i < 0 {
		return fmt.Errorf("账号池没有 %s 开头的账号：先跑 shj-bot provision -n 1 -label a10 -accounts %s", r.f.accountPrefix, r.f.accounts)
	}
	acct := p.Accounts[i]
	r.res.Account = acct.Name
	s := newSession(sessionConfig{base: r.f.base, build: r.f.build}, acct, newStats())
	if err := s.login(ctx); err != nil {
		return err
	}
	if err := s.ensureCharacter(ctx, uint64(time.Now().UnixNano())); err != nil {
		return err
	}
	r.char = s.charID
	var rn pb.SetTestRealmNodeResponse
	if err := r.gm.call(ctx, "SetTestRealmNode", &pb.SetTestRealmNodeRequest{CharacterId: s.charID, RequestId: requestID(), Node: uint32(r.f.playerNode)}, &rn); err != nil {
		return err
	}
	r.c = newEliteClient(s)
	if err := s.connect(ctx, false); err != nil {
		return err
	}
	r.res.ConfigHash = s.configHash
	r.res.ServerBuild = s.c.hs.GetServerBuild()
	fmt.Fprintf(r.out, "进入：%s 节点 %d→%d 配置 %s（本地 %s）\n", acct.Name, rn.GetFromNode(), rn.GetToNode(), s.configHash, r.res.LocalHash)
	return r.c.pump(ctx, 300*time.Millisecond)
}

// loadout switches to the G1 manual and puts the G1 bar on the slots.
func (r *eliteRun) loadout(ctx context.Context) error {
	self := r.c.snap.GetSelf()
	if self.GetManualId() != string(r.g.Manual) {
		if _, err := r.c.assetCommand(ctx, &pb.AssetCommand{Operation: pb.AssetOperation_ASSET_OPERATION_MANUAL_SWITCH,
			Body: &pb.AssetCommand_ManualSwitch{ManualSwitch: &pb.ManualSwitch{ManualId: string(r.g.Manual)}}}); err != nil {
			return err
		}
	}
	slots, err := barSlots(self.GetEquippedSkillIds(), r.res.Bar)
	if err != nil {
		return err
	}
	if !slices.Equal(slots, self.GetEquippedSkillIds()) {
		if _, err := r.c.assetCommand(ctx, &pb.AssetCommand{Operation: pb.AssetOperation_ASSET_OPERATION_SKILL_LOADOUT_SET,
			Body: &pb.AssetCommand_SkillLoadoutSet{SkillLoadoutSet: &pb.SkillLoadoutSet{EquippedSkillIds: slots}}}); err != nil {
			return err
		}
	}
	return r.c.pump(ctx, 500*time.Millisecond)
}

func (r *eliteRun) me() *pb.GmTarget {
	return &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: r.char}}
}

// setRuler gives the character the G1 ruler as GM attribute sources and
// compares the dev host panel with the sim's.
func (r *eliteRun) setRuler(ctx context.Context) error {
	req := &pb.SetAttributesRequest{ReplaceAll: true, Target: r.me(), Overrides: gmOverrides(r.g.Ruler)}
	var res pb.SetAttributesResponse
	if err := r.gm.call(ctx, "SetAttributes", req, &res); err != nil {
		return err
	}
	r.res.PanelSame, r.res.PanelDiff = panelDiff(res.GetStats(), r.g.Panel.Stats)
	return nil
}

func (r *eliteRun) fights(ctx context.Context) error {
	var ds []int64
	for i := range r.f.fights {
		mob, err := r.prepare(ctx)
		if err != nil {
			return err
		}
		self := r.c.snap.GetSelf()
		basic := self.GetBasicAttackSkillId()
		r.res.Basic, r.res.ReachMM = basic, reachOf(r.c, append([]string{basic}, r.res.Bar...))
		fmt.Fprintf(r.out, "第 %d 场：功法 %s 技能栏 %v 普攻 %s 射程 %d；面板 %d 项相等，差 %v\n",
			i+1, self.GetManualId(), self.GetEquippedSkillIds(), basic, r.res.ReachMM, r.res.PanelSame, r.res.PanelDiff)
		fr, err := runEliteFight(ctx, r.c, mob, r.res.Bar, basic, r.res.ReachMM)
		r.res.Fights = append(r.res.Fights, fr)
		fmt.Fprintf(r.out, "第 %d 场：%.2f 秒（击杀 %v 死亡 %v）E01 %d 次、命中 %d、眩晕 %d、躲避移动 %d；生命 %d/%d 最低 %d；精英节点 %d 生命上限 %d；视野内其他玩家 %d\n",
			i+1, fr.DurationS, fr.Killed, fr.Died, fr.E01Casts, fr.E01Hits, fr.Stuns, fr.DodgeMoves, fr.HPStart, fr.HPMax, fr.HPLowest, fr.EliteNode, fr.EliteHPMax, fr.Players)
		for _, n := range fr.Notes {
			fmt.Fprintln(r.out, "  "+n)
		}
		if err != nil {
			return err
		}
		if fr.Killed {
			ds = append(ds, int64(fr.DurationS*1000))
		}
	}
	r.res.MedianS = float64(botpolicy.MedianMs(ds)) / 1000
	fmt.Fprintf(r.out, "中位数 %.2f 秒（%d 场击杀）\n", r.res.MedianS, len(ds))
	if len(ds) != r.f.fights {
		return fmt.Errorf("%d 场里 %d 场击杀", r.f.fights, len(ds))
	}
	return nil
}

// prepare puts the character at the stand point on the pool's map, sets
// the ruler, waits for full HP and MP, clears cooldowns and waits for the
// elite to be in view.
func (r *eliteRun) prepare(ctx context.Context) (uint64, error) {
	stand := geom.Pt{X: int64(r.f.standX * mmPerM), Y: int64(r.f.standY * mmPerM)}
	var tp pb.TeleportResponse
	if err := r.gm.call(ctx, "Teleport", &pb.TeleportRequest{Target: r.me(), MapInstanceId: r.f.mapID + "#1", Position: vec(stand)}, &tp); err != nil {
		return 0, err
	}
	if err := r.c.pump(ctx, time.Second); err != nil {
		return 0, err
	}
	if err := r.setRuler(ctx); err != nil {
		return 0, err
	}
	deadline := time.Now().Add(eliteRegenWait)
	for time.Now().Before(deadline) && (r.c.hp < r.c.hpMax || r.c.mp < r.c.mpMax) {
		if err := r.c.pump(ctx, 200*time.Millisecond); err != nil {
			return 0, err
		}
	}
	fmt.Fprintf(r.out, "传送到 %s %v（快照地图 %s 位置 %v）；生命 %d/%d 灵力 %d/%d；等精英\n", tp.GetMapInstanceId(), ptOfV(tp.GetPosition()),
		r.c.snap.GetMapId(), r.c.at(), r.c.hp, r.c.hpMax, r.c.mp, r.c.mpMax)
	wait, report := time.Now().Add(r.f.eliteWait), time.Now()
	for {
		if time.Since(report) >= 30*time.Second {
			report = time.Now()
			fmt.Fprintf(r.out, "  等精英：视野内 %s\n", viewSummary(r.c.views, r.c.ents))
		}
		if id, ok := eliteTarget(r.c.views, r.f.template, uint32(r.f.node)); ok {
			var cd pb.ClearCooldownsResponse
			if err := r.gm.call(ctx, "ClearCooldowns", &pb.ClearCooldownsRequest{Target: r.me()}, &cd); err != nil {
				return 0, err
			}
			return id, r.c.pump(ctx, 200*time.Millisecond)
		}
		if time.Now().After(wait) {
			return 0, errors.New("精英没有出现在视野里：" + r.f.template)
		}
		if err := r.c.pump(ctx, time.Second); err != nil {
			return 0, err
		}
	}
}
