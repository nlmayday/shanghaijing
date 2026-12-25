package reward

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/rewarddb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Tutorial deliveries (P2-B15; 02_requirements/14 §7.2): the forced
// tutorial hands MQ101's QR-E class weapon over early, and a skip grants
// the same bound basic gear. Both go through the quest reward settlement
// with a TUTORIAL entitlement (source_id the flow, reward_key the bundle),
// one per character and flow: everything is source class QUEST, nothing
// rolls a drop, and what does not fit goes to the reward stash. MQ101's
// own bundle then skips a first_only piece of a slot the tutorial already
// delivered (gearDelivered), so the weapon is never granted twice.

// tutorialSource is the entitlement source_type of a tutorial delivery.
const tutorialSource = "TUTORIAL"

// tutorialBusiness is the business_type of a tutorial delivery's ledger.
const tutorialBusiness = "TUTORIAL_REWARD"

// TutorialSettlement is the settlement event of a character's tutorial
// delivery: the root event of what it grants, the same on every retry.
func TutorialSettlement(character int64, flowID string) string {
	return "reward:tutorial:" + strconv.FormatInt(character, 10) + ":" + flowID
}

// Granter grants reward bundles for other domains inside their own asset
// command's transaction.
type Granter struct{ h handler }

// NewGranter checks the dependencies (the same as Register's).
func NewGranter(d Deps) (*Granter, error) {
	if d.Rules == nil || d.Ledger == nil || d.Cultivator == nil || d.Tests == nil {
		return nil, errors.New("reward: NewGranter needs rules, ledger, cultivator and test accounts")
	}
	return &Granter{h: handler{d: d}}, nil
}

// GrantTutorial grants the bundle for the character's tutorial flow in
// w's transaction. The entitlement is created and consumed once: a
// delivery already made answers SUCCESS with the views and no grant lines
// (delivered false).
func (g *Granter) GrantTutorial(ctx context.Context, w *tx.Work, flowID, bundleID string) (tx.Outcome, bool, error) {
	return g.grantTutorial(ctx, w, flowID, bundleID, nil)
}

// grantTutorial grants the bundle; equipment goes to the ground at drop
// when it is set (DropTutorial), else to the bag or the stash.
func (g *Granter) grantTutorial(ctx context.Context, w *tx.Work, flowID, bundleID string, drop *DropAt) (tx.Outcome, bool, error) {
	rules := g.h.d.Rules()
	b, ok := rules.Bundle(bundleID)
	if !ok {
		return tx.Outcome{}, false, fmt.Errorf("%w: tutorial %s: unknown bundle %q", tx.ErrInvariant, flowID, bundleID)
	}
	in := origin{sourceType: tutorialSource, sourceID: flowID, business: tutorialBusiness,
		counterparty: "tutorial:" + flowID, rewardVersion: b.Ref()}
	s, err := newSettle(ctx, g.h, w, rules, in, TutorialSettlement(w.Cmd.Actor, flowID), b)
	if err != nil {
		return tx.Outcome{}, false, err
	}
	s.drop = drop
	e, err := rewarddb.EnsureEntitlement(ctx, w.Tx, rewarddb.Entitlement{ID: int64(w.IDs.Next()), Character: w.Cmd.Actor,
		SourceType: tutorialSource, SourceID: flowID, RewardKey: b.ID, State: rewarddb.StateCreated,
		Payload: s.payload(), Settlement: s.root}, w.Now)
	if err != nil {
		return tx.Outcome{}, false, err
	}
	if e.State == rewarddb.StateConsumed {
		v, err := s.views(ctx)
		return tx.Success(v), false, err
	}
	out, err := s.runFrom(ctx, e)
	return out, err == nil && out.Status == tx.StatusSuccess, err
}

// runFrom grants the bundle against an entitlement already created.
func (s *settle) runFrom(ctx context.Context, e rewarddb.Entitlement) (tx.Outcome, error) {
	s.ent = e
	if err := s.cultivation(ctx); err != nil {
		return tx.Outcome{}, err
	}
	if err := s.stone(ctx); err != nil {
		return tx.Outcome{}, err
	}
	ps, err := s.pieces(ctx)
	if err != nil {
		return tx.Outcome{}, err
	}
	if err := s.deliver(ctx, ps); err != nil {
		var refused *refusal
		if errors.As(err, &refused) {
			return refused.out, nil
		}
		return tx.Outcome{}, err
	}
	if err := rewarddb.Consume(ctx, s.w.Tx, s.ent.ID, s.b.MaterialMilli, s.granted, s.w.Cmd.RequestID, s.w.Now); err != nil {
		return tx.Outcome{}, err
	}
	return s.finish(ctx)
}

// gearDelivered reports whether a tutorial delivery of the character
// already handed over a piece of the slot (MQ101 不再重复发放教学中已交付的
// 门派武器, 14 §7.2). A tutorial grant itself never skips on this.
func (s *settle) gearDelivered(ctx context.Context, slot build.SlotID) (bool, error) {
	if s.in.sourceType == tutorialSource {
		return false, nil
	}
	keys, err := rewarddb.ConsumedKeys(ctx, s.w.Tx, s.w.Cmd.Actor, tutorialSource)
	if err != nil {
		return false, err
	}
	for _, k := range keys {
		b, ok := s.rules.bundles[k]
		if ok && slices.ContainsFunc(b.Equipment, func(g EquipGrant) bool { return g.Slot == slot }) {
			return true, nil
		}
	}
	return false, nil
}

// Preview lists what the bundle grants a character of the class (the
// tutorial skip offer, TutorialSkipOffer.grants): its cultivation and
// spirit stone, stacks and the class's tutorial gear.
func (r Rules) Preview(bundleID string, class build.ClassID) ([]*pb.RewardGrant, error) {
	b, ok := r.bundles[bundleID]
	if !ok {
		return nil, fmt.Errorf("reward: unknown reward bundle %q", bundleID)
	}
	var out []*pb.RewardGrant
	if b.Cultivation > 0 {
		out = append(out, &pb.RewardGrant{NameKey: cultivationKey, Amount: b.Cultivation, Bound: true})
	}
	for _, g := range b.Items {
		out = append(out, grantLine(r.stackPiece(g.Template, g.Amount, g.Container)))
	}
	for _, g := range b.Equipment {
		tpl, _, err := r.equipTemplate(g, class)
		if err != nil {
			return nil, err
		}
		t := r.templates[tpl]
		out = append(out, &pb.RewardGrant{NameKey: t.nameKey, Amount: 1, Bound: true, RefId: tpl, IconAssetId: t.icon})
	}
	return out, nil
}
