package timelinetest

import "testing"

// The loader turns the timeline testdata into valid parameters, the
// standard anchor and the eight manuals with their bars and mechanics.
func TestLoad(t *testing.T) {
	p, a := Kernel(t, "../testdata")
	if p.Step != 50 || a.HP != 2000 || a.K != 100 || a.BasicInterval != 1000 {
		t.Fatalf("kernel step %d anchor %+v", p.Step, a)
	}
	ms := Manuals(t, "../testdata")
	if len(ms) != 8 {
		t.Fatalf("%d manuals", len(ms))
	}
	du := ms["百草·毒经"]
	if len(du.Bar) != 3 || len(du.Mechanics.Resources) != 2 || du.Mechanics.Resources[1].TickInterval != 1000 || du.AssumeTarget[0] != "in_poison_field" {
		t.Fatalf("毒经 %+v", du)
	}
	if c, ok := du.Skill("BCD-D1"); !ok || c.Cost != 9 || c.Windup != 300 {
		t.Fatalf("BCD-D1 %+v %v", c, ok)
	}
	if c, ok := du.Skill("BCD-A0"); !ok || c.Cooldown != 1000 {
		t.Fatalf("basic %+v %v", c, ok)
	}
	if _, ok := du.Skill("NOPE"); ok {
		t.Fatal("unknown skill found")
	}
	qi, feng, sha := ms["万灵·契兽"], ms["万灵·御风"], ms["青冥·杀伐"]
	if len(qi.Mechanics.Skills) != 1 || qi.Mechanics.Skills[0].Hits != 3 || len(feng.Mechanics.Distance) != 1 || feng.Distance != 6000 {
		t.Fatalf("契兽 %+v 御风 %+v", qi.Mechanics.Skills, feng.Mechanics.Distance)
	}
	if len(sha.Mechanics.Cooldowns) != 1 || len(ms["青冥·青元"].Mechanics.Skills) != 2 || len(ms["镇岳·血煞"].Mechanics.Resources[0].Gains) != 2 {
		t.Fatal("杀伐 / 青元 / 血煞 mechanics not loaded")
	}
}
