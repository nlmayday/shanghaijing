package reward

import (
	"encoding/json"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Reward snapshots (总指挥 2026-12-15, option b): a quest instance freezes
// its bundle's generation inputs at accept (quest_instances.reward_snapshot)
// and the submit grants them, whatever version the configuration is at by
// then. A frozen stack template that has gone off line is replaced by the
// current version's grant at the same position (the refining material by
// the current material of the same chapter), or dropped when nothing
// corresponds; each replacement is audited (quest.reward.version_fallback).
// An offline template is never granted.

// fallback is one audited replacement. frozen is the offline template
// ("" for a row accepted before snapshots: the whole current bundle is
// granted); used is the template granted instead ("" for none).
type fallback struct {
	frozen, used string
}

// RewardSnapshot is the snapshot of a bundle's current version ("{}" for
// no bundle); it implements quest.RewardSnapshots.
func (r Rules) RewardSnapshot(bundleID string) ([]byte, error) {
	if bundleID == "" {
		return []byte("{}"), nil
	}
	b, ok := r.bundles[bundleID]
	if !ok {
		return nil, fmt.Errorf("reward: unknown reward bundle %q", bundleID)
	}
	out, err := json.Marshal(b)
	if err != nil {
		return nil, fmt.Errorf("reward: snapshot of %s: %w", bundleID, err)
	}
	return out, nil
}

// thaw is the bundle an instance's snapshot grants under r, with the
// replacements made and the current version of the bundle ("" when the
// bundle is no longer configured).
func (r Rules) thaw(bundleID string, raw []byte) (Bundle, []fallback, string, error) {
	if bundleID == "" {
		return Bundle{}, nil, "", nil
	}
	var b Bundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return Bundle{}, nil, "", fmt.Errorf("reward: snapshot of %s: %w", bundleID, err)
	}
	cur, hasCur := r.bundles[bundleID]
	used := ""
	if hasCur {
		used = cur.Ref()
	}
	if b.ID == "" {
		if !hasCur {
			return Bundle{}, nil, "", fmt.Errorf("reward: no snapshot and no current version of %q", bundleID)
		}
		return cur, []fallback{{}}, used, nil
	}
	if b.ID != bundleID {
		return Bundle{}, nil, "", fmt.Errorf("reward: snapshot of %q names %q", bundleID, b.ID)
	}
	var fbs []fallback
	b.Items, fbs = r.liveItems(b.Items, cur.Items)
	if b.Material != "" && !r.stack(b.Material) {
		f := fallback{frozen: b.Material, used: r.materials[build.RealmID(b.Chapter)]}
		if !r.stack(f.used) {
			f.used = ""
			b.MaterialMilli, b.Chapter = 0, ""
		}
		b.Material = f.used
		fbs = append(fbs, f)
	}
	return b, fbs, used, nil
}

// liveItems is frozen with each offline template replaced by the current
// grant at the same position (dropped when there is none on line).
func (r Rules) liveItems(frozen, current []ItemGrant) ([]ItemGrant, []fallback) {
	out := make([]ItemGrant, 0, len(frozen))
	var fbs []fallback
	for i, g := range frozen {
		if r.stack(g.Template) {
			out = append(out, g)
			continue
		}
		f := fallback{frozen: g.Template}
		if i < len(current) && r.stack(current[i].Template) {
			f.used = current[i].Template
			out = append(out, current[i])
		}
		fbs = append(fbs, f)
	}
	return out, fbs
}

// stack reports whether id is an on-line stack template.
func (r Rules) stack(id string) bool {
	t, ok := r.templates[id]
	return ok && !t.equipment && t.limit >= 1
}

// bundleOf is the bundle the instance's snapshot grants; each replacement
// is audited in the submit transaction's events.
func bundleOf(w *tx.Work, rules Rules, in questdb.Instance) (Bundle, error) {
	b, fbs, used, err := rules.thaw(in.RewardBundleID, in.RewardSnapshot)
	if err != nil {
		return Bundle{}, fmt.Errorf("%w: quest instance %d: %w", tx.ErrInvariant, in.ID, err)
	}
	for _, f := range fbs {
		w.Emit(telemetry.Event{Name: EventVersionFallback, Class: telemetry.ClassBusiness,
			OccurredUnixMs: w.Now.UnixMilli(), Character: w.Cmd.Actor, Account: w.Cmd.Account,
			RequestID: w.Cmd.RequestID, RootEventID: Settlement(in.ID), Fields: []telemetry.Field{
				telemetry.String("quest_id", in.QuestID), telemetry.Int("quest_instance_id", in.ID),
				telemetry.String("reward_version", in.RewardVersion), telemetry.String("used_version", used),
				telemetry.String("frozen_item", f.frozen), telemetry.String("used_item", f.used)}})
	}
	return b, nil
}
