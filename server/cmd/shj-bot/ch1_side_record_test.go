package main

import (
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Per side quest: accept, completion, duration, the time it filled at the
// gate, cultivation and spirit stones; per gate: the waiting against the
// side quest time inside it.
func TestRecorderSideQuestsAndGateFill(t *testing.T) {
	t0 := time.Unix(1000, 0)
	r := newCh1Recorder(t0)
	r.enter("pre:qb", t0)
	r.gateWait("境界节点 2（接取时 1）", 10*time.Minute)
	r.sideAccepted("sa", "qb", t0.Add(time.Minute))
	r.sideGate("sa", 3*time.Minute)
	r.sidePrep("qb", 30*time.Second)
	r.sideCompleted("sa", t0.Add(4*time.Minute), false)
	r.sideReward("sa", 30, 12)
	r.cultivation(30, pb.SourceClass_SOURCE_CLASS_QUEST, t0.Add(4*time.Minute)) // the push after the hand-in: not twice
	r.sideAccepted("st", "qb", t0.Add(5*time.Minute))
	r.sideGate("st", time.Minute)
	r.questStone(10, t0.Add(6*time.Minute)) // arrives before the tracker drops st
	r.sideCompleted("st", t0.Add(6*time.Minute), true)
	r.cultivation(25, pb.SourceClass_SOURCE_CLASS_QUEST, t0.Add(6*time.Minute))
	r.sideAccepted("sx", "qb", t0.Add(7*time.Minute))

	rows := r.sideRows()
	if len(rows) != 3 {
		t.Fatalf("rows %+v", rows)
	}
	a, st, x := rows[0], rows[1], rows[2]
	if a.Quest != "sa" || a.AcceptS != 60 || a.CompleteS != 240 || a.DurationS != 180 || a.GateS != 180 || a.Cultivation != 30 || a.SpiritStones != 12 {
		t.Fatalf("sa %+v", a)
	}
	if st.Cultivation != 25 || st.SpiritStones != 10 || !st.Completed {
		t.Fatalf("st %+v", st)
	}
	if x.Completed || x.DurationS != 0 {
		t.Fatalf("sx not completed: %+v", x)
	}
	fill := r.gateFill([]string{"qa", "qb"})
	if len(fill) != 1 {
		t.Fatalf("fill %+v", fill)
	}
	f := fill[0]
	if f.Quest != "qb" || f.GateWaitS != 600 || f.SideS != 240 || f.PrepS != 30 || f.FillPct != 45 || f.SideQuests != 3 {
		t.Fatalf("gate fill %+v", f)
	}
	md := r.sideMarkdown([]string{"qa", "qb"}, t0.Add(8*time.Minute))
	for _, want := range []string{"### 支线任务", "| sa | qb |", "### 支线时间与门槛等待对比", "| qb | 10:00 | 4:00 | 0:30 | 45% |"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown lacks %q:\n%s", want, md)
		}
	}
	if p := r.phase("pre:qb"); p.Cultivation != 55 {
		t.Fatalf("the gate phase counts both side rewards once: %d", p.Cultivation)
	}
}
