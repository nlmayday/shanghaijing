package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// ch1SideRec is one side quest of the run.
type ch1SideRec struct {
	quest, gate       string
	accept, complete  time.Time
	completed, auto   bool
	gateT             time.Duration
	cult, stone       int64
	gotCult, gotStone bool
}

// ch1Loose is a quest-sourced reward push nobody claimed yet: a reward
// delivered without a hand-in may arrive before the tracker drops the
// quest.
type ch1Loose struct{ cult, stone int64 }

// ch1SideBook is the recorder's side quest part: the records in accept
// order, the time spent walking to take side quests per gate, the auto
// delivered quest still waiting for its pushed rewards, unclaimed pushes,
// and whether the next quest cultivation push belongs to a hand-in whose
// result already counted it.
type ch1SideBook struct {
	recs     []*ch1SideRec
	prep     map[string]time.Duration
	open     *ch1SideRec
	loose    []ch1Loose
	dropCult bool
}

// ch1SideRow is one side quest of the report (JSON side_quests).
type ch1SideRow struct {
	Quest        string  `json:"quest"`
	Gate         string  `json:"gate"`
	Completed    bool    `json:"completed"`
	Auto         bool    `json:"auto_delivered"`
	AcceptS      float64 `json:"accept_s"`
	CompleteS    float64 `json:"complete_s,omitempty"`
	DurationS    float64 `json:"duration_s,omitempty"`
	GateS        float64 `json:"gate_s"`
	Cultivation  int64   `json:"cultivation"`
	SpiritStones int64   `json:"spirit_stones"`
}

// ch1GateFill compares one realm gate's waiting with the side quest time
// inside it (JSON gate_fill).
type ch1GateFill struct {
	Quest      string  `json:"quest"`
	GateWaitS  float64 `json:"gate_wait_s"`
	SideS      float64 `json:"side_s"`
	PrepS      float64 `json:"prep_s"`
	FillPct    int     `json:"fill_pct"`
	SideQuests int     `json:"side_quests"`
}

func (r *ch1Recorder) sideRec(q string) *ch1SideRec {
	for _, s := range r.sd.recs {
		if s.quest == q {
			return s
		}
	}
	return nil
}

// hasSide reports whether quest q was recorded as accepted.
func (r *ch1Recorder) hasSide(q string) bool { return r.sideRec(q) != nil }

// sideAccepted records side quest q accepted at the gate of main quest
// gate ("" outside gates).
func (r *ch1Recorder) sideAccepted(q, gate string, at time.Time) {
	if r.sideRec(q) == nil {
		r.sd.recs = append(r.sd.recs, &ch1SideRec{quest: q, gate: gate, accept: at})
	}
}

// sideGate adds gate waiting time spent on accepted side quest q.
func (r *ch1Recorder) sideGate(q string, d time.Duration) {
	if s := r.sideRec(q); s != nil {
		s.gateT += d
	}
}

// sidePrep adds gate waiting time spent going to take a side quest.
func (r *ch1Recorder) sidePrep(gate string, d time.Duration) {
	if r.sd.prep == nil {
		r.sd.prep = map[string]time.Duration{}
	}
	r.sd.prep[gate] += d
}

// sideCompleted records q done at at: handed in (its result's grants come
// through sideReward) or delivered by the server (auto: the rewards come
// as pushes, before or after this).
func (r *ch1Recorder) sideCompleted(q string, at time.Time, auto bool) {
	s := r.sideRec(q)
	if s == nil {
		s = &ch1SideRec{quest: q, accept: at}
		r.sd.recs = append(r.sd.recs, s)
	}
	if s.completed {
		return
	}
	s.completed, s.complete, s.auto = true, at, auto
	r.lastQuest = q
	r.sd.open = nil
	if !auto {
		return
	}
	for _, l := range r.sd.loose {
		r.creditSide(s, l.cult, l.stone)
	}
	r.sd.loose = nil
	if !s.gotCult || !s.gotStone {
		r.sd.open = s
	}
}

// sideReward credits a hand-in result's cultivation and spirit stones; the
// cultivation push that follows is not counted again.
func (r *ch1Recorder) sideReward(q string, cult, stone int64) {
	if s := r.sideRec(q); s != nil {
		r.creditSide(s, cult, stone)
	}
	r.sd.dropCult = cult > 0
}

// expectQuestPush notes a main quest hand-in whose result counted the
// cultivation: its push is dropped as before.
func (r *ch1Recorder) expectQuestPush() { r.sd.dropCult = true }

// creditSide adds a reward to s; its cultivation also counts for the
// current phase (the gate's).
func (r *ch1Recorder) creditSide(s *ch1SideRec, cult, stone int64) {
	if cult > 0 {
		s.cult += cult
		s.gotCult = true
		r.current().Cultivation += cult
	}
	if stone > 0 {
		s.stone += stone
		s.gotStone = true
	}
	if s == r.sd.open && s.gotCult && s.gotStone {
		r.sd.open = nil
	}
}

// sideCultivation takes a quest-sourced cultivation push when it belongs
// to side quest bookkeeping; false leaves it to the main quest rules.
func (r *ch1Recorder) sideCultivation(d int64) bool {
	switch {
	case r.sd.dropCult:
		r.sd.dropCult = false
	case r.sd.open != nil && !r.sd.open.gotCult:
		r.creditSide(r.sd.open, d, 0)
	case r.lastQuest != "" && r.rewarded[r.lastQuest]:
		r.sd.loose = append(r.sd.loose, ch1Loose{cult: d})
	default:
		return false
	}
	return true
}

// questStone is a pushed quest-sourced spirit stone gain.
func (r *ch1Recorder) questStone(n int64, _ time.Time) {
	if s := r.sd.open; s != nil && !s.gotStone {
		r.creditSide(s, 0, n)
		return
	}
	r.sd.loose = append(r.sd.loose, ch1Loose{stone: n})
}

func (r *ch1Recorder) sideRows() []ch1SideRow {
	rows := make([]ch1SideRow, 0, len(r.sd.recs))
	for _, s := range r.sd.recs {
		row := ch1SideRow{Quest: s.quest, Gate: s.gate, Completed: s.completed, Auto: s.auto, AcceptS: s.accept.Sub(r.start).Seconds(),
			GateS: s.gateT.Seconds(), Cultivation: s.cult, SpiritStones: s.stone}
		if s.completed {
			row.CompleteS, row.DurationS = s.complete.Sub(r.start).Seconds(), s.complete.Sub(s.accept).Seconds()
		}
		rows = append(rows, row)
	}
	return rows
}

// gateFill is, per main quest with gate waiting or side quests, the wait
// against the side quest time spent inside it.
func (r *ch1Recorder) gateFill(chain []string) []ch1GateFill {
	var out []ch1GateFill
	for _, id := range chain {
		f := ch1GateFill{Quest: id, PrepS: r.sd.prep[id].Seconds()}
		if p := r.phase("pre:" + id); p != nil {
			f.GateWaitS = p.GateWait.Seconds()
		}
		for _, s := range r.sd.recs {
			if s.gate == id {
				f.SideS += s.gateT.Seconds()
				f.SideQuests++
			}
		}
		if f.GateWaitS == 0 && f.SideQuests == 0 {
			continue
		}
		if f.GateWaitS > 0 {
			f.FillPct = int(math.Round((f.SideS + f.PrepS) * 100 / f.GateWaitS))
		}
		out = append(out, f)
	}
	return out
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// sideMarkdown is the side quest table and the gate comparison.
func (r *ch1Recorder) sideMarkdown(chain []string, _ time.Time) string {
	var b strings.Builder
	if rows := r.sideRows(); len(rows) > 0 {
		b.WriteString("\n### 支线任务（门槛期）\n\n| 支线 | 所在门槛（下一主线） | 接取 | 完成 | 接取→完成 | 门槛内用时 | 修为 | 灵石 |\n|---|---|---|---|---|---|---|---|\n")
		for _, row := range rows {
			done, dur := "未完成", "—"
			if row.Completed {
				done, dur = mmss(secs(row.CompleteS)), mmss(secs(row.DurationS))
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %d | %d |\n", row.Quest, orDash(row.Gate), mmss(secs(row.AcceptS)), done, dur,
				mmss(secs(row.GateS)), row.Cultivation, row.SpiritStones)
		}
	}
	if fill := r.gateFill(chain); len(fill) > 0 {
		b.WriteString("\n### 支线时间与门槛等待对比\n\n| 门槛（下一主线） | 门槛等待 | 支线用时（门槛内） | 走去接取 | 占比 | 其余（刷怪等） | 支线数 |\n|---|---|---|---|---|---|---|\n")
		for _, f := range fill {
			rest := max(f.GateWaitS-f.SideS-f.PrepS, 0)
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %d%% | %s | %d |\n", f.Quest, mmss(secs(f.GateWaitS)), mmss(secs(f.SideS)),
				mmss(secs(f.PrepS)), f.FillPct, mmss(secs(rest)), f.SideQuests)
		}
	}
	return b.String()
}
