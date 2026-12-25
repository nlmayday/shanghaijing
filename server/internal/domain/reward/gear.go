package reward

import (
	"context"
	"fmt"
	"hash/fnv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// microPerBPS converts aptitude basis points to the stored parts per
// million (equipment_instances.aptitude_micro).
const microPerBPS = 100

// stackPiece is a stack grant of a template.
func (r Rules) stackPiece(template string, amount int64, container string) piece {
	t := r.templates[template]
	return piece{template: template, amount: amount, limit: t.limit, container: container, source: SourceQuest,
		nameKey: t.nameKey, icon: t.icon}
}

// gear generates the bundle's QR-E tutorial pieces for the character's
// class (25 §3): the slot's G0 template of the generation node's realm,
// through item.GenerateTutorial with RNG_GEN keyed by the settlement event
// and slot, so a retry rolls the same affix. A first_only grant is skipped
// when the character already holds a template of the slot.
func (s *settle) gear(ctx context.Context) ([]piece, error) {
	if len(s.b.Equipment) == 0 {
		return nil, nil
	}
	class, _, err := s.st.Wearer(ctx, s.w.Cmd.Actor)
	if err != nil {
		return nil, err
	}
	var out []piece
	for _, g := range s.b.Equipment {
		tpl, held, err := s.rules.equipTemplate(g, build.ClassID(class))
		if err != nil {
			return nil, err
		}
		if g.FirstOnly {
			skip, err := s.firstOnlySkip(ctx, g.Slot, held)
			if err != nil {
				return nil, err
			}
			if skip {
				continue
			}
		}
		eq, err := s.generate(g, tpl, build.ClassID(class))
		if err != nil {
			return nil, err
		}
		t := s.rules.templates[tpl]
		out = append(out, piece{template: tpl, amount: 1, limit: 1, equipment: true, container: ContainerBag,
			source: SourceQuest, nameKey: t.nameKey, icon: t.icon, eq: eq})
	}
	return out, nil
}

// firstOnlySkip reports whether a first_only grant of the slot is skipped:
// the character holds a template of it, or a tutorial already delivered a
// piece of the slot (P2-B15).
func (s *settle) firstOnlySkip(ctx context.Context, slot build.SlotID, held []string) (bool, error) {
	has, err := s.st.HoldsEquipment(ctx, s.w.Cmd.Actor, s.w.Cmd.Account, held)
	if err != nil || has {
		return has, err
	}
	return s.gearDelivered(ctx, slot)
}

// genEvent is the RNG_GEN key of a tutorial piece: FNV-64a of the
// settlement event and the slot.
func genEvent(settlement string, slot build.SlotID) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(settlement + "/" + string(slot))) // hash.Hash.Write never fails
	return h.Sum64()
}

func (s *settle) generate(g EquipGrant, tpl string, class build.ClassID) (*instance.Equipment, error) {
	ev := genEvent(s.root, g.Slot)
	qualified := s.rules.qualified[s.rules.manuals[class]][g.Slot]
	res, err := item.GenerateTutorial(s.rules.item, item.TutorialRequest{GenEventID: ev, Template: build.TemplateID(tpl),
		Node: g.Node, Grade: g.Grade, Aptitude: g.Aptitude, AffixCount: g.AffixCount, AffixTier: g.AffixTier,
		Qualified: qualified, Entitlement: s.b.ID}, contract.PlatformStreams{})
	if err != nil {
		return nil, fmt.Errorf("reward: generate %s: %w", tpl, err)
	}
	inst := res.Instance
	band, err := item.AptitudeBandOf(s.rules.item, inst.Aptitude)
	if err != nil {
		return nil, fmt.Errorf("reward: aptitude band: %w", err)
	}
	affixes := make([]instance.Affix, len(inst.Affixes))
	for i, a := range inst.Affixes {
		affixes[i] = instance.Affix{AffixID: string(a.AffixID), Tier: a.Tier, Value: a.Value}
	}
	return &instance.Equipment{ItemLevel: inst.ItemLevel, Node: int(inst.Node), SlotID: string(inst.Slot),
		QualityID: string(inst.Grade), AptitudeBandID: band, AptitudeMicro: int64(inst.Aptitude) * microPerBPS,
		Affixes: affixes, BaseShare: int64(inst.BaseShare), ProgressionEntitlement: inst.ProgressionEntitlement != "",
		OriginalOwnerID: s.w.Cmd.Actor, RuleVersion: res.FormulaVersion, SeedBranch: fmt.Sprintf("RNG_GEN/%d", ev)}, nil
}
