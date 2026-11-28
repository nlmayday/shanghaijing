package sim

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

// ParseQuestOccupancy reads the quest content items of the B line's
// expectation file (rules/econ/testdata/quest_occupancy.txt, "item" rows:
// realm sub stones cultivation material_milli per_hour_milli). Quest content
// is entered in P2 and P7; until then this file is the content input.
func ParseQuestOccupancy(r io.Reader) (map[build.RealmID][]econ.ContentItem, error) {
	out := map[build.RealmID][]econ.ContentItem{}
	sc := bufio.NewScanner(r)
	for ln := 1; sc.Scan(); ln++ {
		f := strings.Fields(sc.Text())
		if len(f) == 0 || f[0] != "item" {
			continue
		}
		if len(f) != 7 {
			return nil, fmt.Errorf("sim: occupancy line %d: %d fields, want 7", ln, len(f))
		}
		var n [4]int64
		for i := range n {
			v, err := strconv.ParseInt(f[3+i], 10, 64)
			if err != nil || v < 0 {
				return nil, fmt.Errorf("sim: occupancy line %d: field %q", ln, f[3+i])
			}
			n[i] = v
		}
		realm := build.RealmID(f[1])
		out[realm] = append(out[realm], econ.ContentItem{Sub: econ.SubBudgetID(f[2]),
			Vector:       econ.RewardVector{SpiritStone: n[0] * 1000, Cultivation: n[1] * 1000, Material: n[2]},
			PerHourMilli: n[3]})
	}
	return out, sc.Err()
}

// Ledger is shj-sim ledger (P0-D13): every realm's budget accounts and
// quest sub-accounts with cap, use and headroom per effective hour, and the
// quest occupancy totals (P0-G07, 00 §3–§3.4).
func Ledger(in LedgerInput) (Report, error) {
	r := Report{Command: "ledger"}
	if len(in.Occupancy) == 0 {
		r.Notes = append(r.Notes, "未给任务内容：任务子账实际占用按 0 列出（任务内容在 P2、P7 录入）。")
	} else {
		r.Notes = append(r.Notes, "任务内容尚未录入配置（P2、P7）：任务子账实际占用取 B 线期望文件 rules/econ/testdata/quest_occupancy.txt 的设计条目，经 econ.QuestOccupancy 摊销。")
	}
	totals := Section{Title: "任务预算实际占用合计", Columns: []string{"realm", "stone_r", "cult_s", "material", "accounts", "over"}}
	var details []Section
	for _, realm := range in.Params.Realms {
		lines, _, err := LedgerLines(in, realm.Realm)
		if err != nil {
			return r, err
		}
		over := 0
		sec := Section{Title: "账户明细 " + string(realm.Realm),
			Columns: []string{"account", "parent", "resource", "unit", "cap", "used", "headroom", "within", "flags"}}
		var quest LedgerLine
		for _, l := range lines {
			if !l.Within() {
				over++
				r.Review = append(r.Review, fmt.Sprintf("%s %s %s 超上限：占用 %s，上限 %s", realm.Realm, l.Account, l.Resource, microStr(l.UsedMicro), microStr(l.CapMicro)))
			}
			sec.Rows = append(sec.Rows, ledgerRow(l))
		}
		quest = questTotals(in, realm.Realm)
		totals.Rows = append(totals.Rows, []string{string(realm.Realm), microStr(quest.CapMicro), microStr(quest.UsedMicro), microStr(quest.CapAbsMicro),
			strconv.Itoa(len(lines)), strconv.Itoa(over)})
		details = append(details, sec)
	}
	r.Sections = append([]Section{totals}, details...)
	return r, nil
}

// questTotals packs the occupancy totals of a realm (stone r, cult S,
// material) into one line's three micro fields for the totals table.
func questTotals(in LedgerInput, realm build.RealmID) LedgerLine {
	items, ok := in.Occupancy[realm]
	if !ok {
		return LedgerLine{}
	}
	occ, err := econ.QuestOccupancy(in.Params, realm, items)
	if err != nil {
		return LedgerLine{}
	}
	return LedgerLine{CapMicro: toMicro(occ.Total.StoneR), UsedMicro: toMicro(occ.Total.CultS), CapAbsMicro: toMicro(occ.Total.Material)}
}

func ledgerRow(l LedgerLine) []string {
	var flags []string
	capS, head := microStr(l.CapMicro), microStr(l.CapMicro-l.UsedMicro)
	if l.Uncapped {
		flags = append(flags, "未设上限")
		capS, head = "—", "—"
	}
	if l.OutsideNatural {
		flags = append(flags, "不计自然预算")
	}
	return []string{l.Account, l.Parent, l.Resource, l.Unit, capS, microStr(l.UsedMicro), head, strconv.FormatBool(l.Within()), strings.Join(flags, "、")}
}

// microStr prints a micro amount as a decimal with trailing zeros dropped.
func microStr(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatInt(v/Micro, 10)
	if frac := v % Micro; frac != 0 {
		s += "." + strings.TrimRight(fmt.Sprintf("%06d", frac), "0")
	}
	if neg {
		s = "-" + s
	}
	return s
}
