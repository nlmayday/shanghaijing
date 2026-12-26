package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// trackKills adds this step to the attribution of every kill in progress
// (targets the bot has damaged that are still alive in view): closing in
// on the current target counts as chase, any step spent on something
// else as away.
func (b *ch1Bot) trackKills(dt time.Duration) {
	for id := range b.c.firstHit {
		if v := b.s.st.entities[id]; v == nil || !v.alive {
			continue
		}
		a := b.c.killAcc(id)
		switch {
		case b.target != id:
			a.away += dt
		case b.br.mv.moving:
			a.chase += dt
		}
	}
}

// ch1KillSample is one timed kill with its attribution.
type ch1KillSample struct {
	dur, approach, chase, away time.Duration
	attackers                  int
}

// ch1KillSplit is the mean attribution of a set of kills of one template.
type ch1KillSplit struct {
	Template  string  `json:"template"`
	Set       string  `json:"set"` // "all" or "slow" (slower than the median)
	Count     int     `json:"count"`
	MeanS     float64 `json:"mean_s"`
	ApproachS float64 `json:"approach_s"` // before the first damage, not in MeanS
	ChaseS    float64 `json:"chase_s"`
	AwayS     float64 `json:"away_s"`
	FightS    float64 `json:"fight_s"` // MeanS − ChaseS − AwayS
	Attackers float64 `json:"attackers"`
	MultiPct  float64 `json:"multi_attacker_pct"` // kills with two or more distinct attackers
}

func splitOf(template, set string, s []ch1KillSample) ch1KillSplit {
	out := ch1KillSplit{Template: template, Set: set, Count: len(s)}
	if len(s) == 0 {
		return out
	}
	var dur, appr, chase, away time.Duration
	var att, multi int
	for _, k := range s {
		dur, appr, chase, away = dur+k.dur, appr+k.approach, chase+k.chase, away+k.away
		att += k.attackers
		if k.attackers >= 2 {
			multi++
		}
	}
	n := float64(len(s))
	out.MeanS, out.ApproachS, out.ChaseS, out.AwayS = dur.Seconds()/n, appr.Seconds()/n, chase.Seconds()/n, away.Seconds()/n
	out.FightS = out.MeanS - out.ChaseS - out.AwayS
	out.Attackers, out.MultiPct = float64(att)/n, float64(multi)*100/n
	return out
}

// killSplits is, per template, the attribution of all kills and of those
// slower than the median (where the long tail comes from).
func (r *ch1Recorder) killSplits() []ch1KillSplit {
	names := make([]string, 0, len(r.samples))
	for t := range r.samples {
		names = append(names, t)
	}
	sort.Strings(names)
	var out []ch1KillSplit
	for _, t := range names {
		s := append([]ch1KillSample(nil), r.samples[t]...)
		sort.Slice(s, func(i, j int) bool { return s[i].dur < s[j].dur })
		med := s[len(s)/2].dur
		var slow []ch1KillSample
		for _, k := range s {
			if k.dur > med {
				slow = append(slow, k)
			}
		}
		out = append(out, splitOf(t, "all", s), splitOf(t, "slow", slow))
	}
	return out
}

func (r *ch1Recorder) killSplitMarkdown() string {
	sp := r.killSplits()
	if len(sp) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n### 击杀用时拆分（首次伤害到击杀；慢 = 慢于中位数的那些）\n\n")
	b.WriteString("| 怪物 | 范围 | 次数 | 平均（秒） | 其中追击 | 其中被打断（在打别的） | 其中原地打 | 首击前接近（不计入） | 平均同时攻击者 | 两只以上攻击者占比 |\n|---|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range sp {
		set := "全部"
		if s.Set == "slow" {
			set = "慢"
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %.1f | %.1f | %.1f | %.1f | %.1f | %.2f | %.0f%% |\n", s.Template, set, s.Count, s.MeanS, s.ChaseS, s.AwayS, s.FightS, s.ApproachS, s.Attackers, s.MultiPct)
	}
	return b.String()
}

// ch1RestStats are the rest and potion counters of a run.
type ch1RestStats struct {
	Rests         int           `json:"rests"`
	RestTime      time.Duration `json:"rest_ns"`
	RestSharePct  float64       `json:"rest_share_pct"`
	Interruptions int           `json:"rest_interruptions"`
	PotionsUsed   int           `json:"potions_used"`
	PotionsBought int64         `json:"potions_bought"`
	StonesSpent   int64         `json:"spirit_stones_spent"`
	// Purchases and BuysRefused count confirmed and refused ShopBuy
	// commands; LastShopSkip is the last reason restock did not buy.
	Purchases    int    `json:"potion_purchases"`
	BuysRefused  int    `json:"potion_buys_refused"`
	LastShopSkip string `json:"last_shop_skip,omitempty"`
	Breaker      string `json:"breaker,omitempty"`
	restStart    time.Time
}

func (r *ch1Recorder) restBegan(at time.Time) { r.rest.restStart = at }

func (r *ch1Recorder) restEnded(at time.Time) {
	if r.rest.restStart.IsZero() {
		return
	}
	r.rest.Rests++
	r.rest.RestTime += at.Sub(r.rest.restStart)
	r.rest.restStart = time.Time{}
}

func (r *ch1Recorder) restInterrupted() { r.rest.Interruptions++ }
func (r *ch1Recorder) potionUsed()      { r.rest.PotionsUsed++ }

func (r *ch1Recorder) potionBought(qty, cost int64) {
	r.rest.Purchases++
	r.rest.PotionsBought += qty
	r.rest.StonesSpent += cost
}

func (r *ch1Recorder) potionBuyRefused()      { r.rest.BuysRefused++ }
func (r *ch1Recorder) shopSkipped(why string) { r.rest.LastShopSkip = why }

// restSharePct is the share of the run spent resting, in percent.
func restSharePct(rest, total time.Duration) float64 {
	if total <= 0 {
		return 0
	}
	return float64(rest) * 100 / float64(total)
}

// restMarkdown is the rest line and the potion line (or that the run had
// no potion to use).
func (r *ch1Recorder) restMarkdown(havePotion bool, total time.Duration) string {
	s := r.rest
	out := fmt.Sprintf("休息 %d 次，共 %s（占总时间 %.1f%%），被打断 %d 次（休息时挨打、还手）\n\n", s.Rests, mmss(s.RestTime), restSharePct(s.RestTime, total), s.Interruptions)
	if !havePotion {
		return out + "药品：新手期没有可用的回血药（配置里本图没有出售归血散的商店）\n\n"
	}
	out += fmt.Sprintf("药品：用药 %d 瓶，买药 %d 次共 %d 瓶，花灵石 %d，买药被拒 %d 次", s.PotionsUsed, s.Purchases, s.PotionsBought, s.StonesSpent, s.BuysRefused)
	if s.LastShopSkip != "" {
		out += "；最后一次没去买的原因：" + s.LastShopSkip
	}
	out += "\n\n"
	if s.Breaker != "" {
		out += "熔断：" + s.Breaker + "，之后停用药剂优先、不喝药不买药，只靠休息继续跑\n\n"
	}
	return out + fmt.Sprintf("冒烟检查：喝药 %s 补货 %s 休息 %s\n\n", tick(s.PotionsUsed > 0), tick(s.Purchases > 0), tick(s.Rests > 0))
}

func (r *ch1Recorder) breakerTripped(why string) { r.rest.Breaker = why }

func tick(ok bool) string {
	if ok {
		return "✓"
	}
	return "✗"
}
