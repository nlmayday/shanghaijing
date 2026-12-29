package quest

import "fmt"

// The personal-investigation alternative (P2-B15; 02_requirements/14 §8.1
// “个人调查替代目标保证低人口时可推进剧情，但不发妖王稀有池奖励”, QUEST-B02
// MQ106; ISS-333④).
//
//   - objectives.alternative_for names the world event the objective is
//     the personal investigation of. A quest whose objectives all name the
//     same event is an alternative quest (Quest.AlternativeFor): it is
//     accepted, progressed and submitted like any quest, and completes
//     through those objectives alone, so it never waits on the event and
//     completes while no public event is running.
//   - Its reward bundle must carry no rare asset (reward_bundles.
//     rare_asset_count 0, read explicitly): the event's rare pool is the
//     event's own reward, never the alternative's. Binding refuses
//     otherwise, so the server cannot run with such a configuration.
//   - A quest mixing alternative and ordinary objectives (or alternatives
//     of two events) would need the either-or objective group (“参与事件
//     或完成个人调查”), which this phase does not implement (ISS-333④,
//     留待狐王事件): with ALL_OBJECTIVES the player would have to do both.
//     Binding refuses it rather than mis-run it.

// bundleRareCounts reads each reward bundle's rare_asset_count; a bundle
// without the field is absent from the map.
func bundleRareCounts(src Source) map[string]int64 {
	out := map[string]int64{}
	for _, row := range src.ActiveRows(BundlesTable) {
		if n, ok := wholeNumber(row["rare_asset_count"]); ok {
			out[str(row["id"])] = n
		}
	}
	return out
}

// bindAlternative sets q.AlternativeFor from its objectives and checks the
// alternative's rules above.
func bindAlternative(q Quest, rare map[string]int64) (Quest, error) {
	event, ordinary := "", 0
	for _, o := range q.Objectives {
		switch {
		case o.AlternativeFor == "":
			ordinary++
		case event == "":
			event = o.AlternativeFor
		case o.AlternativeFor != event:
			return Quest{}, fmt.Errorf("quest: %s: objectives are alternatives of %s and %s (either-or objective "+
				"groups are not implemented, ISS-333④)", q.ID, event, o.AlternativeFor)
		}
	}
	if event == "" {
		return q, nil
	}
	if ordinary > 0 {
		return Quest{}, fmt.Errorf("quest: %s: mixes alternatives of %s with %d ordinary objectives (either-or "+
			"objective groups are not implemented, ISS-333④)", q.ID, event, ordinary)
	}
	if q.RewardBundleID != "" {
		n, ok := rare[q.RewardBundleID]
		if !ok || n != 0 {
			return Quest{}, fmt.Errorf("quest: %s: personal investigation of %s: reward bundle %s rare_asset_count %v, "+
				"want 0 (no rare pool reward, 14 §8.1)", q.ID, event, q.RewardBundleID, rareText(n, ok))
		}
	}
	q.AlternativeFor = event
	return q, nil
}

func rareText(n int64, ok bool) string {
	if !ok {
		return "missing"
	}
	return fmt.Sprint(n)
}
