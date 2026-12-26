package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Stages a death belongs to: waiting for the node gate (a "pre:" phase)
// or in a quest (every other phase, the tutorial included).
const (
	stageGate  = "gate"
	stageQuest = "quest"
)

var stageLabel = map[string]string{stageGate: "门槛等待", stageQuest: "任务中"}

// ch1KillTime is one monster template's time from first damage to kill.
type ch1KillTime struct {
	Template string  `json:"template"`
	Count    int     `json:"count"`
	MeanS    float64 `json:"mean_s"`
	MedianS  float64 `json:"median_s"`
}

// ch1Source is damage taken from one attacker template with one skill.
type ch1Source struct {
	Template string `json:"template"`
	Kind     string `json:"kind"` // "basic" or "skill"
	Skill    string `json:"skill_id"`
	Hits     int    `json:"hits"`
	Damage   int64  `json:"damage"`
}

// ch1DeathInfo is one death with the sources of the last deathWindow.
type ch1DeathInfo struct {
	AtS         float64     `json:"at_s"`
	Phase       string      `json:"phase"`
	Stage       string      `json:"stage"`
	TotalDamage int64       `json:"total_damage"`
	Sources     []ch1Source `json:"sources"`
}

// ch1StageTotal is a source summed over all deaths of one stage.
type ch1StageTotal struct {
	Stage string `json:"stage"`
	ch1Source
}

// isBasicSkill tells a basic attack from a skill: monsters' basics are the
// N01/N02 skills (data/config/monster), the classes' are *_a0; an empty
// skill id counts as basic.
func isBasicSkill(id string) bool {
	return id == "" || strings.HasPrefix(id, "n01_") || strings.HasPrefix(id, "n02_") || strings.HasSuffix(id, "_a0")
}

func stageOf(phase string) string {
	if strings.HasPrefix(phase, "pre:") {
		return stageGate
	}
	return stageQuest
}

func (r *ch1Recorder) killTimed(template string, d time.Duration) {
	r.durs[template] = append(r.durs[template], d)
}

// killTimes is mean and median kill time per template, sorted by name.
func (r *ch1Recorder) killTimes() []ch1KillTime {
	var out []ch1KillTime
	for t, ds := range r.durs {
		if len(ds) == 0 {
			continue
		}
		s := append([]time.Duration(nil), ds...)
		sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
		var sum time.Duration
		for _, d := range s {
			sum += d
		}
		med := s[len(s)/2]
		if len(s)%2 == 0 {
			med = (s[len(s)/2-1] + s[len(s)/2]) / 2
		}
		out = append(out, ch1KillTime{Template: t, Count: len(s), MeanS: (sum / time.Duration(len(s))).Seconds(), MedianS: med.Seconds()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Template < out[j].Template })
	return out
}

func groupHits(hits []ch1Hit) ([]ch1Source, int64) {
	idx := map[string]*ch1Source{}
	var total int64
	for _, h := range hits {
		kind := "skill"
		if isBasicSkill(h.skill) {
			kind = "basic"
		}
		k := h.template + "|" + kind + "|" + h.skill
		if idx[k] == nil {
			idx[k] = &ch1Source{Template: h.template, Kind: kind, Skill: h.skill}
		}
		idx[k].Hits++
		idx[k].Damage += h.hp
		total += h.hp
	}
	return sortedSources(idx), total
}

func sortedSources(idx map[string]*ch1Source) []ch1Source {
	out := make([]ch1Source, 0, len(idx))
	for _, s := range idx {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Damage != out[j].Damage {
			return out[i].Damage > out[j].Damage
		}
		a, b := out[i], out[j]
		return a.Template+a.Kind+a.Skill < b.Template+b.Kind+b.Skill
	})
	return out
}

// deathHits records the sources of the death that just happened.
func (r *ch1Recorder) deathHits(at time.Time, hits []ch1Hit) {
	src, total := groupHits(hits)
	name := r.current().Name
	r.deaths = append(r.deaths, ch1DeathInfo{AtS: at.Sub(r.start).Seconds(), Phase: name, Stage: stageOf(name), TotalDamage: total, Sources: src})
}

func (r *ch1Recorder) deathReports() []ch1DeathInfo { return r.deaths }

// deathSourceTotals sums the sources of all deaths per stage.
func (r *ch1Recorder) deathSourceTotals() []ch1StageTotal {
	var out []ch1StageTotal
	for _, stage := range []string{stageGate, stageQuest} {
		idx := map[string]*ch1Source{}
		for _, d := range r.deaths {
			if d.Stage != stage {
				continue
			}
			for _, s := range d.Sources {
				k := s.Template + "|" + s.Kind + "|" + s.Skill
				if idx[k] == nil {
					idx[k] = &ch1Source{Template: s.Template, Kind: s.Kind, Skill: s.Skill}
				}
				idx[k].Hits += s.Hits
				idx[k].Damage += s.Damage
			}
		}
		for _, s := range sortedSources(idx) {
			out = append(out, ch1StageTotal{Stage: stage, ch1Source: s})
		}
	}
	return out
}

// ch1Policy is the healing policy of a run (also written to the JSON).
type ch1Policy struct {
	PotionBelowPct int  `json:"potion_below_pct"`
	PotionFirst    bool `json:"potion_first"`
	RestBelowPct   int  `json:"rest_below_pct"`
	ResumeAtPct    int  `json:"resume_at_pct"`
	PotionStock    int  `json:"potion_stock"`
}

// ch1TableHeader opens the markdown with the healing policy used.
func ch1TableHeader(p ch1Policy) string {
	first := "关"
	if p.PotionFirst {
		first = "开"
	}
	return fmt.Sprintf("回血策略：血量低于 %d%% 时喝药；先吃药：%s；血量低于 %d%% 时休息，回到 %d%% 继续；药品补货到 %d 瓶\n\n",
		p.PotionBelowPct, first, p.RestBelowPct, p.ResumeAtPct, p.PotionStock)
}

// extraMarkdown is the kill-time table and the death-source tables.
func (r *ch1Recorder) extraMarkdown() string {
	var b strings.Builder
	if kt := r.killTimes(); len(kt) > 0 {
		b.WriteString("\n### 每种怪平均击杀时间（首次伤害到击杀）\n\n| 怪物 | 次数 | 平均（秒） | 中位数（秒） |\n|---|---|---|---|\n")
		for _, k := range kt {
			fmt.Fprintf(&b, "| %s | %d | %.1f | %.1f |\n", k.Template, k.Count, k.MeanS, k.MedianS)
		}
	}
	b.WriteString(r.killSplitMarkdown())
	if len(r.deaths) == 0 {
		return b.String()
	}
	b.WriteString("\n### 死亡前 10 秒伤害来源\n\n| 第几次 | 阶段 | 时刻 | 总伤害 | 来源（怪物/类型/技能：次数，伤害） |\n|---|---|---|---|---|\n")
	for i, d := range r.deaths {
		var parts []string
		for _, s := range d.Sources {
			parts = append(parts, fmt.Sprintf("%s/%s/%s：%d 次 %d", s.Template, s.Kind, orDash(s.Skill), s.Hits, s.Damage))
		}
		fmt.Fprintf(&b, "| %d | %s（%s） | %s | %d | %s |\n", i+1, stageLabel[d.Stage], d.Phase, mmss(time.Duration(d.AtS*float64(time.Second))), d.TotalDamage, orDash(strings.Join(parts, "；")))
	}
	b.WriteString("\n### 死亡伤害来源合计（按阶段）\n\n| 阶段 | 怪物 | 类型 | 技能 | 次数 | 伤害 |\n|---|---|---|---|---|---|\n")
	for _, t := range r.deathSourceTotals() {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %d | %d |\n", stageLabel[t.Stage], t.Template, t.Kind, orDash(t.Skill), t.Hits, t.Damage)
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
