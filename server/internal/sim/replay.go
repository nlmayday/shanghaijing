package sim

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
)

// Replay is shj-sim replay <ID> (P0-D11): it re-runs the run a matrix,
// duel or rotation report named and prints its event stream and the
// stream's hash; the same ID always gives the same stream.
func Replay(e *CombatEnv, id string) (Report, error) {
	spec, err := parseRunID(id)
	if err != nil {
		return Report{}, err
	}
	res, _, err := e.run(spec)
	if err != nil {
		return Report{}, err
	}
	r := Report{Command: "replay", Notes: []string{"重放 ID：" + id, "事件哈希：" + eventHash(res), "内核重放 ID：" + res.ReplayID,
		fmt.Sprintf("结束：%s，时长 %s 秒，胜方 %d，事件 %d 条", res.EndReason, secs(res.Duration), res.WinnerSide, len(res.Events))}}
	sum := Section{Title: "分项", Columns: []string{"combatant", "total_damage", "total_healing", "mp_spent", "control_ms", "dps_60", "burst_3", "ehp", "recovery_5"}}
	for _, b := range res.Breakdown {
		m := b.Metrics
		sum.Rows = append(sum.Rows, []string{b.CombatantID, i64(b.TotalDamage), i64(b.TotalHealing), i64(b.ResourceSpent), i64(int64(b.ControlApplied)),
			f1(m.DPS60), i64(m.Burst3), i64(m.EHP), i64(m.Recovery5)})
	}
	ev := Section{Title: "事件流水", Columns: []string{"at_ms", "seq", "kind", "source", "target", "skill", "hp_damage", "heal", "shield", "control", "note"}}
	for _, x := range res.Events {
		ev.Rows = append(ev.Rows, eventRow(x))
	}
	r.Sections = []Section{sum, ev}
	return r, nil
}

func eventRow(x timeline.Event) []string {
	ctl := ""
	if x.Control.Applied {
		ctl = i64(int64(x.Control.Duration))
	}
	return []string{i64(int64(x.At)), i64(int64(x.Seq)), string(x.Kind), x.Source, x.Target, string(x.Skill),
		i64(x.Damage.HPDamage), i64(x.Heal.Effective), i64(x.Shield.Effective), ctl, x.Note}
}
