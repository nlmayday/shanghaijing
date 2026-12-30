package loot

import (
	"context"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// GM-spawned deaths (ISS-411②, 总指挥 2026-12-31): a monster a GM session
// spawned settles as a test death whoever kills it. Its drops are created
// test-marked (they keep the mark whoever picks them up, ISS-407), so it
// can never yield a regular xian or shen soul. Spirit stone, cultivation
// and kill-objective progress reach only test accounts' characters: a
// regular wallet takes no test credit (wallet.ErrTestSourceLive) and a
// regular character's growth and quests take nothing from a GM object.

// gmView is what a settlement writes of its plan: a GM-spawned death's
// grants and kill-hook characters narrowed to test accounts' characters;
// any other plan as it is.
type gmView struct {
	grants   []lootplan.Grant
	eligible []int64
}

// viewOf resolves the view before the transaction (account reads go
// through the pool, as the recipients' do).
func (s *Service) viewOf(ctx context.Context, p lootplan.Plan, recips map[int64]recipient) (gmView, error) {
	if !p.Source.GMSpawned {
		return gmView{grants: p.Grants, eligible: p.Attribution.Eligible}, nil
	}
	v := gmView{grants: []lootplan.Grant{}, eligible: []int64{}}
	for _, g := range p.Grants {
		if recips[g.CharacterID].test {
			v.grants = append(v.grants, g)
		}
	}
	for _, c := range p.Attribution.Eligible {
		test := false
		if r, ok := recips[c]; ok {
			test = r.test
		} else {
			var err error
			if test, err = s.characterIsTest(ctx, c); err != nil {
				return gmView{}, err
			}
		}
		if test {
			v.eligible = append(v.eligible, c)
		}
	}
	return v, nil
}
