package cast

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// passiveNodes reads manuals.passive_nodes into, per manual, the node
// effects of realms 0..i in realm order (index i: kit.Realms[i]), the
// same accumulation the timeline binding uses for its mechanics.
func passiveNodes(src bind.Source, realms []build.RealmID, effects map[string]*EffectDef) (map[build.ManualID][][]string, error) {
	out := map[build.ManualID][][]string{}
	for _, m := range src.ActiveRows("skill/manuals") {
		id := build.ManualID(str(m["manual_id"]))
		byRealm := map[string][]string{}
		nodes, _ := m["passive_nodes"].([]any)
		for _, n := range nodes {
			nm, _ := n.(map[string]any)
			ids, _ := nm["effect_ids"].([]any)
			for _, v := range ids {
				if _, ok := effects[str(v)]; !ok {
					return nil, fmt.Errorf("cast: book: manual %s node effect %s not in skill/effects", id, str(v))
				}
				byRealm[str(nm["realm_id"])] = append(byRealm[str(nm["realm_id"])], str(v))
			}
		}
		var acc []string
		cum := make([][]string, 0, len(realms))
		for _, r := range realms {
			acc = append(acc, byRealm[string(r)]...)
			cum = append(cum, slices.Clone(acc))
		}
		out[id] = cum
	}
	return out, nil
}

// Passives are the node effects of manual m a character at node has
// reached (manuals.passive_nodes of its realm and every realm before it,
// in realm then configuration order). The slice is shared: read only.
func (b *Book) Passives(m build.ManualID, node build.Node) []string {
	cum, ok := b.passives[m]
	if !ok {
		return nil
	}
	a, err := realm.Anchors(b.realm, node)
	if err != nil {
		return nil
	}
	i := slices.Index(b.kit.Realms, a.Realm)
	if i < 0 || i >= len(cum) {
		return nil
	}
	return cum[i]
}
