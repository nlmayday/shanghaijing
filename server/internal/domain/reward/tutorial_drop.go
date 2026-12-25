package reward

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/rewarddb"
)

// The tutorial weapon on the ground (ISS-331, 总指挥 2026-12-25; 14 §7.2
// “拾取绑定门派武器”): the forced tutorial's delivery puts the bundle's
// equipment at the player's feet instead of the bag, as a ground drop only
// that character may pick, in the same transaction as the entitlement
// (one asset fact: the instance exists from here on, location GROUND, a
// ground_drops row of source TUTORIAL). The pickup is the ordinary PICKUP;
// at its expiry asset/loot claims it for the owner, and a full bag sends it
// to the reward stash through StashDrop.

// DropAt is where and until when a tutorial delivery's equipment lies on
// the ground: the map loop's position of the player (tx.Command.Spot) and
// the absolute claim time (QUEST-TUTORIAL-V1 weapon_drop_claim_ms after
// the delivery). The drop is protected for its whole life.
type DropAt struct {
	Spot      tx.Spot
	ExpiresAt time.Time
}

// DropTutorial is GrantTutorial with the bundle's equipment dropped at
// spot until expiresAt (stacks, stone and cultivation, none in the
// tutorial weapon bundle, are granted as usual). A delivery already made
// answers SUCCESS without grant lines, like GrantTutorial.
func (g *Granter) DropTutorial(ctx context.Context, w *tx.Work, flowID, bundleID string, spot tx.Spot,
	expiresAt time.Time) (tx.Outcome, bool, error) {
	at := DropAt{Spot: spot, ExpiresAt: expiresAt}
	if !at.Spot.Known() || !at.ExpiresAt.After(w.Now) {
		return tx.Outcome{}, false, fmt.Errorf("%w: tutorial %s: drop at %+v", tx.ErrInvariant, flowID, at)
	}
	return g.grantTutorial(ctx, w, flowID, bundleID, &at)
}

// dropPiece creates one equipment piece on the ground with its owner-only
// drop row (bound to the character, source class QUEST as any tutorial
// delivery; the ledger row of its appearance is written by instance.Create).
func (s *settle) dropPiece(ctx context.Context, p piece) error {
	dropID := int64(s.w.IDs.Next())
	if err := s.create(ctx, p, 1, instance.AtRef(instance.LocGround, dropID, 0)); err != nil {
		return err
	}
	at := s.drop
	return lootdb.InsertDrop(ctx, s.w.Tx, lootdb.Drop{DropID: dropID, Source: lootplan.SourceTutorial,
		Entitlement: s.ent.ID, ItemID: s.assets[len(s.assets)-1], Kind: lootplan.RollEquipment, MapID: at.Spot.MapID,
		MapInstance: at.Spot.MapInstance, PosXMM: max(at.Spot.XMM, 0), PosYMM: max(at.Spot.YMM, 0),
		State: lootplan.StateProtected, Owner: lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: s.w.Cmd.Actor},
		ProtectedUntil: at.ExpiresAt, ExpiresAt: at.ExpiresAt, CreatedAt: s.w.Now})
}

// StashDrop implements asset/loot.Overflow: the claimed tutorial weapon
// whose owner's bag is full becomes one reward stash entry under the
// drop's entitlement (AVAILABLE while the stash has room and nothing is
// queued, else DELIVERING, 15 §9.2), and the instance moves GROUND →
// PENDING_CLAIM. Returns the stash view.
func (g *Granter) StashDrop(ctx context.Context, w *tx.Work, op *instance.Op, it instance.Item, entitlement int64) (*pb.AssetViewSync, error) {
	if entitlement == 0 {
		return nil, errors.New("reward: stash drop without entitlement")
	}
	rules := g.h.d.Rules()
	e, err := rewarddb.EntitlementByID(ctx, w.Tx, entitlement)
	if err != nil {
		return nil, err
	}
	nameKey := e.RewardKey
	if b, ok := rules.Bundle(e.RewardKey); ok {
		nameKey = b.NameKey
	}
	t := rules.templates[it.TemplateID]
	grants, err := json.Marshal([]*pb.RewardGrant{{NameKey: t.nameKey, Amount: it.Amount, Bound: true, RefId: it.TemplateID,
		IconAssetId: t.icon}})
	if err != nil {
		return nil, fmt.Errorf("reward: stash drop grants: %w", err)
	}
	claim, err := insertClaim(ctx, w, rules, e.ID, nameKey, grants)
	if err != nil {
		return nil, err
	}
	if _, err := instance.Move(ctx, newStore(w), op, it.ID, it.Version,
		instance.AtRef(instance.LocPendingClaim, claim, w.Cmd.Actor)); err != nil {
		return nil, fmt.Errorf("reward: stash drop %d: %w", it.ID, err)
	}
	v := &pb.AssetViewSync{Full: true}
	if err := pendingInto(ctx, w.Tx, v, w.Cmd.Actor, rules); err != nil {
		return nil, err
	}
	return v, nil
}
