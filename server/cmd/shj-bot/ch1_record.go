package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ch1Phase is one stretch of the run: the tutorial, the way to a quest
// ("pre:<id>", including any node gate) or a quest from accept to submit.
type ch1Phase struct {
	Name        string         `json:"name"`
	Start       time.Time      `json:"start"`
	End         time.Time      `json:"end"`
	Kills       map[string]int `json:"kills"`
	Deaths      int            `json:"deaths"`
	Cultivation int64          `json:"cultivation"`
	GateWait    time.Duration  `json:"gate_wait_ns"`
	Gate        string         `json:"gate,omitempty"`
}

// ch1Row is one quest of the report.
type ch1Row struct {
	Quest          string
	PreDuration    time.Duration
	Gate           string
	GateWait       time.Duration
	PreKills       map[string]int
	PreCultivation int64
	Duration       time.Duration
	Kills          map[string]int
	Deaths         int
	PreDeaths      int
	Cultivation    int64
	Accepted       bool
	Submitted      bool
}

// ch1Recorder splits the run into phases and counts per phase. A quest's
// reward cultivation arrives just after its submit, so QUEST-sourced
// cultivation goes to the quest submitted last.
type ch1Recorder struct {
	start     time.Time
	phases    []*ch1Phase
	cur       *ch1Phase
	submits   map[string]time.Time
	lastQuest string
	// rewarded are quests whose reward cultivation came from the submit
	// result's grants (the server pushes no CultivationChanged for it, seen
	// 2026-12-26); a QUEST-sourced CultivationChanged for them is not
	// counted twice.
	rewarded map[string]bool
	// durs are kill times per template (first damage to kill) and deaths
	// the damage sources before each death, for the extra report sections.
	durs   map[string][]time.Duration
	deaths []ch1DeathInfo
	// samples are the timed kills with their attribution; rest counts
	// rests and potions.
	samples map[string][]ch1KillSample
	rest    ch1RestStats
	// sd are the side quests (ch1_side_record.go).
	sd ch1SideBook
}

func newCh1Recorder(start time.Time) *ch1Recorder {
	return &ch1Recorder{start: start, submits: map[string]time.Time{}, rewarded: map[string]bool{}, durs: map[string][]time.Duration{},
		samples: map[string][]ch1KillSample{}}
}

func (r *ch1Recorder) phase(name string) *ch1Phase {
	for _, p := range r.phases {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// enter switches to phase name (a no-op when already in it).
func (r *ch1Recorder) enter(name string, at time.Time) {
	if r.cur != nil && r.cur.Name == name {
		return
	}
	if r.cur != nil {
		r.cur.End = at
	}
	if p := r.phase(name); p != nil { // re-entered (e.g. after a reconnect)
		r.cur = p
		return
	}
	r.cur = &ch1Phase{Name: name, Start: at, Kills: map[string]int{}}
	r.phases = append(r.phases, r.cur)
}

func (r *ch1Recorder) current() *ch1Phase {
	if r.cur == nil {
		r.enter("start", r.start)
	}
	return r.cur
}

func (r *ch1Recorder) kill(template string, _ time.Time) { r.current().Kills[template]++ }
func (r *ch1Recorder) death(time.Time)                   { r.current().Deaths++ }

func (r *ch1Recorder) cultivation(d int64, src pb.SourceClass, _ time.Time) {
	if src == pb.SourceClass_SOURCE_CLASS_QUEST && r.sideCultivation(d) {
		return
	}
	if src == pb.SourceClass_SOURCE_CLASS_QUEST && r.lastQuest != "" {
		if r.rewarded[r.lastQuest] {
			return
		}
		if p := r.phase(r.lastQuest); p != nil {
			p.Cultivation += d
			return
		}
	}
	r.current().Cultivation += d
}

func (r *ch1Recorder) submitted(quest string, at time.Time) {
	r.submits[quest] = at
	r.lastQuest = quest
	if p := r.phase(quest); p != nil {
		p.End = at
	}
}

// rewardCultivation credits a submit result's cultivation to its quest.
func (r *ch1Recorder) rewardCultivation(quest string, amount int64) {
	if amount <= 0 {
		return
	}
	if p := r.phase(quest); p != nil {
		p.Cultivation += amount
		r.rewarded[quest] = true
	}
}

func (r *ch1Recorder) gateWait(gate string, d time.Duration) {
	p := r.current()
	p.GateWait += d
	if gate != "" {
		p.Gate = gate
	}
}

func (r *ch1Recorder) record(ev ch1Event) {
	switch {
	case ev.kill != "":
		r.kill(ev.kill, ev.at)
		if ev.timed {
			r.killTimed(ev.kill, ev.killDur)
			r.samples[ev.kill] = append(r.samples[ev.kill], ch1KillSample{dur: ev.killDur, approach: ev.approach, chase: ev.chase, away: ev.away, attackers: ev.attackers})
		}
	case ev.death:
		r.death(ev.at)
		r.deathHits(ev.at, ev.hits)
	case ev.cult != 0:
		r.cultivation(ev.cult, ev.source, ev.at)
	case ev.stone != 0:
		r.questStone(ev.stone, ev.at)
	}
}

// questRows builds one row per quest of chain.
func (r *ch1Recorder) questRows(chain []string) []ch1Row {
	var rows []ch1Row
	for _, id := range chain {
		row := ch1Row{Quest: id, Kills: map[string]int{}, PreKills: map[string]int{}}
		if p := r.phase("pre:" + id); p != nil {
			row.PreKills, row.PreCultivation, row.Gate, row.GateWait, row.PreDeaths = p.Kills, p.Cultivation, p.Gate, p.GateWait, p.Deaths
			end := p.End
			if q := r.phase(id); q != nil {
				end = q.Start
			}
			if !end.IsZero() {
				row.PreDuration = end.Sub(p.Start)
			}
		}
		if q := r.phase(id); q != nil {
			row.Accepted = true
			row.Kills, row.Deaths, row.Cultivation = q.Kills, q.Deaths, q.Cultivation
			if at, ok := r.submits[id]; ok {
				row.Submitted, row.Duration = true, at.Sub(q.Start)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func killList(k map[string]int) string {
	if len(k) == 0 {
		return "—"
	}
	keys := make([]string, 0, len(k))
	for t := range k {
		keys = append(keys, t)
	}
	sort.Strings(keys)
	var parts []string
	for _, t := range keys {
		parts = append(parts, fmt.Sprintf("%s×%d", t, k[t]))
	}
	return strings.Join(parts, " ")
}

func mmss(d time.Duration) string {
	d = d.Round(time.Second)
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}

// markdown is the per-quest table plus the tutorial line and totals.
func (r *ch1Recorder) markdown(chain []string, now time.Time) string {
	var b strings.Builder
	if t := r.phase(phaseTutorial); t != nil {
		end := t.End
		if end.IsZero() {
			end = now
		}
		fmt.Fprintf(&b, "强制教学（tutorial）：%s，击杀 %s，死亡 %d，修为 +%d\n\n", mmss(end.Sub(t.Start)), killList(t.Kills), t.Deaths, t.Cultivation)
	}
	b.WriteString("| 任务 | 接取前用时（含门槛） | 门槛 | 门槛等待 | 门槛期击杀 | 门槛期修为 | 接取→交付 | 任务中击杀 | 死亡（前/中） | 任务中修为（含奖励） |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|\n")
	for _, row := range r.questRows(chain) {
		dur := "未接取"
		if row.Accepted {
			dur = "未交付"
		}
		if row.Submitted {
			dur = mmss(row.Duration)
		}
		gate := row.Gate
		if gate == "" {
			gate = "无"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %s | %s | %d/%d | %d |\n", row.Quest, mmss(row.PreDuration), gate, mmss(row.GateWait),
			killList(row.PreKills), row.PreCultivation, dur, killList(row.Kills), row.PreDeaths, row.Deaths, row.Cultivation)
	}
	return b.String()
}
