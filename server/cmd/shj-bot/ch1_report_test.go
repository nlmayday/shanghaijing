package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func ch1TestFlags(t *testing.T, args ...string) (ch1Flags, error) {
	t.Helper()
	var f ch1Flags
	fs := newCh1FlagSet(&f, io.Discard, func(string) string { return "" })
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	return f, f.validate()
}

func TestCh1RestFlagDefaultsAndValidation(t *testing.T) {
	f, err := ch1TestFlags(t, "-base", "http://x")
	if err != nil || f.restBelow != 60 || f.resumeAt != 90 {
		t.Fatalf("defaults: %+v err %v", f, err)
	}
	f, err = ch1TestFlags(t, "-base", "http://x", "-rest-below-pct", "40", "-resume-at-pct", "80")
	if err != nil || f.restBelow != 40 || f.resumeAt != 80 {
		t.Fatalf("set: %+v err %v", f, err)
	}
	for _, bad := range [][]string{{"-rest-below-pct", "0"}, {"-rest-below-pct", "95"}, {"-resume-at-pct", "101"}, {"-rest-below-pct", "70", "-resume-at-pct", "60"}} {
		if _, err := ch1TestFlags(t, append([]string{"-base", "http://x"}, bad...)...); err == nil {
			t.Fatalf("%v should be rejected", bad)
		}
	}
}

func TestRestDecision(t *testing.T) {
	cases := []struct {
		hp, hpMax, below, until int64
		resting, want           bool
	}{
		{59, 100, 60, 90, false, true},  // under the threshold starts resting
		{60, 100, 60, 90, false, false}, // at the threshold does not
		{70, 100, 60, 90, true, true},   // keeps resting until the resume share
		{90, 100, 60, 90, true, false},
		{39, 100, 40, 90, false, true},
		{50, 100, 40, 90, false, false},
	}
	for _, c := range cases {
		if got := restDecision(c.hp, c.hpMax, c.below, c.until, c.resting); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func dmg(src, dst uint64, skill string, hp int64) *pb.WorldEvent {
	return &pb.WorldEvent{Event: &pb.WorldEvent_DamageDealt{DamageDealt: &pb.DamageDealt{SourceEntityId: src, TargetEntityId: dst, SkillId: skill, HpDamage: hp}}}
}

func died(id, killer uint64) *pb.WorldEvent {
	return &pb.WorldEvent{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{EntityId: id, KillerEntityId: killer}}}
}

func ch1StateWithMonsters() *ch1State {
	c := newCh1State()
	c.self = 5
	c.tmpl[9], c.tmpl[10], c.tmpl[11] = "m9", "m9", "m_elite"
	return c
}

func TestKillTimeFromFirstDamage(t *testing.T) {
	c := ch1StateWithMonsters()
	t0 := time.Unix(1000, 0)
	c.applyEvent(dmg(5, 9, "a0", 10), t0)
	c.applyEvent(dmg(5, 9, "s1", 10), t0.Add(2*time.Second))
	c.applyEvent(died(9, 5), t0.Add(4*time.Second))
	c.applyEvent(died(10, 5), t0.Add(5*time.Second)) // no damage event of the bot seen for it
	ev := c.takeEvents()
	if len(ev) != 2 || ev[0].kill != "m9" || !ev[0].timed || ev[0].killDur != 4*time.Second || ev[1].timed {
		t.Fatalf("events %+v", ev)
	}
}

func TestRecorderKillTimeMeanMedian(t *testing.T) {
	t0 := time.Unix(1000, 0)
	r := newCh1Recorder(t0)
	for _, s := range []int{2, 4, 12} {
		r.killTimed("m9", time.Duration(s)*time.Second)
	}
	r.killTimed("m_elite", 3*time.Second)
	r.killTimed("m_elite", 5*time.Second)
	r.kill("m_untimed", t0)
	got := r.killTimes()
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	e, m := got[0], got[1] // sorted by template: m9 after m_elite? check by name
	if e.Template != "m_elite" {
		e, m = m, e
	}
	if m.Template != "m9" || m.Count != 3 || m.MeanS != 6 || m.MedianS != 4 {
		t.Fatalf("m9 %+v", m)
	}
	if e.Count != 2 || e.MeanS != 4 || e.MedianS != 4 {
		t.Fatalf("elite %+v", e)
	}
	md := r.extraMarkdown()
	for _, want := range []string{"每种怪平均击杀时间", "| m9 | 3 | 6.0 | 4.0 |"} {
		if !strings.Contains(md, want) {
			t.Fatalf("lacks %q:\n%s", want, md)
		}
	}
}

func TestDeathSourcesLastTenSeconds(t *testing.T) {
	c := ch1StateWithMonsters()
	t0 := time.Unix(1000, 0)
	c.applyEvent(dmg(9, 5, "n01_bite_m9", 30), t0)                    // 12 s before: outside the window
	c.applyEvent(dmg(9, 5, "n01_bite_m9", 20), t0.Add(4*time.Second)) // basic
	c.applyEvent(dmg(10, 5, "n01_bite_m9", 15), t0.Add(6*time.Second))
	c.applyEvent(dmg(11, 5, "e01_m_elite", 50), t0.Add(8*time.Second)) // skill
	c.applyEvent(dmg(5, 11, "a0", 99), t0.Add(9*time.Second))          // the bot's own damage is not a source
	c.applyEvent(dmg(77, 5, "", 5), t0.Add(10*time.Second))            // unknown attacker, empty skill = basic
	c.applyEvent(died(5, 11), t0.Add(12*time.Second))
	ev := c.takeEvents()
	if len(ev) != 1 || !ev[0].death {
		t.Fatalf("events %+v", ev)
	}
	r := newCh1Recorder(t0)
	r.enter("pre:qa", t0)
	r.record(ev[0])
	r.enter("qa", t0.Add(time.Minute))
	r.record(ch1Event{at: t0.Add(2 * time.Minute), death: true, hits: []ch1Hit{{template: "m9", skill: "n01_bite_m9", hp: 7}}})
	ds := r.deathReports()
	if len(ds) != 2 {
		t.Fatalf("%+v", ds)
	}
	d := ds[0]
	if d.Phase != "pre:qa" || d.Stage != stageGate || d.TotalDamage != 90 {
		t.Fatalf("death %+v", d)
	}
	want := map[string]int64{"m9|basic|n01_bite_m9": 35, "m_elite|skill|e01_m_elite": 50, "?|basic|": 5}
	if len(d.Sources) != len(want) {
		t.Fatalf("sources %+v", d.Sources)
	}
	for _, s := range d.Sources {
		if want[s.Template+"|"+s.Kind+"|"+s.Skill] != s.Damage {
			t.Fatalf("source %+v", s)
		}
	}
	if ds[1].Stage != stageQuest {
		t.Fatalf("second %+v", ds[1])
	}
	agg := r.deathSourceTotals()
	if len(agg) != 4 { // gate: 3 sources, quest: 1
		t.Fatalf("agg %+v", agg)
	}
	md := r.extraMarkdown()
	for _, want := range []string{"死亡前 10 秒伤害来源", "门槛等待", "任务中"} {
		if !strings.Contains(md, want) {
			t.Fatalf("lacks %q:\n%s", want, md)
		}
	}
	t.Log("\n" + md)
}

func TestCh1OutputRecordsRestThresholds(t *testing.T) {
	o := ch1Output{RestBelowPct: 60, ResumeAtPct: 90}
	var buf bytes.Buffer
	if err := writeJSON("", &buf, o); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(buf.Bytes(), &m)
	if m["rest_below_pct"] != float64(60) || m["resume_at_pct"] != float64(90) {
		t.Fatalf("%s", buf.String())
	}
	h := ch1TableHeader(ch1Policy{PotionBelowPct: 50, PotionFirst: false, RestBelowPct: 60, ResumeAtPct: 90, PotionStock: 5})
	for _, want := range []string{"60%", "90%", "50%", "先吃药：关", "5 瓶"} {
		if !strings.Contains(h, want) {
			t.Fatalf("header lacks %q: %s", want, h)
		}
	}
	h = ch1TableHeader(ch1Policy{PotionBelowPct: 60, PotionFirst: true, RestBelowPct: 40, ResumeAtPct: 80, PotionStock: 8})
	for _, want := range []string{"40%", "80%", "60%", "先吃药：开", "8 瓶"} {
		if !strings.Contains(h, want) {
			t.Fatalf("header lacks %q: %s", want, h)
		}
	}
}

func TestCh1PolicyFlags(t *testing.T) {
	f, err := ch1TestFlags(t, "-base", "http://x")
	if err != nil || f.potionBelow != 50 || f.potionFirst || f.potionStock != 5 {
		t.Fatalf("defaults: %+v err %v", f, err)
	}
	f, err = ch1TestFlags(t, "-base", "http://x", "-potion-below-pct", "60", "-potion-first", "-potion-stock", "8", "-rest-below-pct", "40", "-resume-at-pct", "80")
	if err != nil || f.potionBelow != 60 || !f.potionFirst || f.potionStock != 8 {
		t.Fatalf("set: %+v err %v", f, err)
	}
	if p := f.policy(); p.PotionBelowPct != 60 || !p.PotionFirst || p.RestBelowPct != 40 || p.ResumeAtPct != 80 || p.PotionStock != 8 {
		t.Fatalf("policy: %+v", p)
	}
	for _, bad := range [][]string{{"-potion-below-pct", "0"}, {"-potion-below-pct", "101"}, {"-potion-stock", "0"}} {
		if _, err := ch1TestFlags(t, append([]string{"-base", "http://x"}, bad...)...); err == nil {
			t.Fatalf("%v should be rejected", bad)
		}
	}
}
