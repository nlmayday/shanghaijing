package reward

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/rewarddb"
)

// shelves reads the character's bag and quest bag as planning shelves (a
// missing container is nil: everything for it goes to the stash).
func shelves(ctx context.Context, st *itemdb.Store, character, account int64) (map[string]*shelf, error) {
	out := map[string]*shelf{}
	for _, kind := range []string{ContainerBag, ContainerQuestBag} {
		c, ok, err := st.ContainerOf(ctx, character, account, kind)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		items, err := st.ItemsIn(ctx, c.ID)
		if err != nil {
			return nil, fmt.Errorf("reward: container %d: %w", c.ID, err)
		}
		out[kind] = newShelf(c.ID, kind, c.Capacity, items)
	}
	return out, nil
}

// deliver puts the pieces into the bag and quest bag; what does not fit
// goes to one stash entry. A stack is merged into a matching stack through
// MergeIn (ISS-278), else created in free slots.
func (s *settle) deliver(ctx context.Context, ps []piece) error {
	if len(ps) == 0 {
		return nil
	}
	sh, err := shelves(ctx, s.st, s.w.Cmd.Actor, s.w.Cmd.Account)
	if err != nil {
		return err
	}
	var left []piece
	for _, p := range ps {
		s.grants = append(s.grants, grantLine(p))
		if s.drop != nil && p.equipment {
			if err := s.dropPiece(ctx, p); err != nil {
				return err
			}
			continue
		}
		box := sh[p.container]
		l, ok := box.place(p, s.w.Cmd.Actor)
		if !ok {
			left = append(left, p)
			continue
		}
		if err := s.land(ctx, box, p, l); err != nil {
			return err
		}
	}
	return s.stash(ctx, left)
}

func grantLine(p piece) *pb.RewardGrant {
	return &pb.RewardGrant{NameKey: p.nameKey, Amount: p.amount, Bound: true, RefId: p.template, IconAssetId: p.icon}
}

// land applies one planned piece.
func (s *settle) land(ctx context.Context, box *shelf, p piece, l landing) error {
	if l.into != nil {
		it, err := instance.MergeIn(ctx, s.st, s.op, l.into.ID, l.into.Version, p.amount, p.limit, SourceQuest)
		if err != nil {
			return fmt.Errorf("reward: merge into %d: %w", l.into.ID, err)
		}
		s.assets = append(s.assets, it.ID)
		return nil
	}
	for i, slot := range l.slots {
		at := instance.InSlot(instance.LocBag, box.id, box.kind, slot, s.w.Cmd.Actor)
		if err := s.create(ctx, p, l.amounts[i], at); err != nil {
			return err
		}
	}
	return nil
}

// create writes one new character-bound QUEST instance.
func (s *settle) create(ctx context.Context, p piece, amount int64, at instance.Place) error {
	kind := instance.KindStack
	if p.equipment {
		kind = instance.KindEquipment
	}
	it := instance.Item{ID: int64(s.w.IDs.Next()), Kind: kind, TemplateID: p.template, Amount: amount,
		Binding: instance.BoundToCharacter, BoundOwnerID: s.w.Cmd.Actor,
		Source: instance.Source{Class: SourceQuest, EventID: s.root}, RootEventID: s.root, Place: at}
	made, err := instance.Create(ctx, s.st, s.op, it, p.eq)
	if err != nil {
		return fmt.Errorf("reward: create %s: %w", p.template, err)
	}
	s.assets = append(s.assets, made.ID)
	return nil
}

// stash writes the pieces that did not fit as one stash entry: AVAILABLE
// while the stash has room and nothing is queued, else DELIVERING (15
// §9.2). P2 entries do not expire.
func (s *settle) stash(ctx context.Context, left []piece) error {
	if len(left) == 0 {
		return nil
	}
	lines := make([]*pb.RewardGrant, len(left))
	for i, p := range left {
		lines[i] = grantLine(p)
	}
	grants, err := json.Marshal(lines)
	if err != nil {
		return fmt.Errorf("reward: stash grants: %w", err)
	}
	if s.claim, err = insertClaim(ctx, s.w, s.rules, s.ent.ID, s.b.NameKey, grants); err != nil {
		return err
	}
	at := instance.AtRef(instance.LocPendingClaim, s.claim, s.w.Cmd.Actor)
	for _, p := range left {
		for rest := p.amount; rest > 0; rest -= min(rest, p.limit) {
			if err := s.create(ctx, p, min(rest, p.limit), at); err != nil {
				return err
			}
		}
	}
	return nil
}

// insertClaim writes a new stash entry of the actor with its grant lines:
// AVAILABLE while the stash has room and nothing is queued, else
// DELIVERING (15 §9.2). P2 entries do not expire.
func insertClaim(ctx context.Context, w *tx.Work, rules Rules, entitlement int64, nameKey string, grants []byte) (int64, error) {
	open, err := rewarddb.OpenClaims(ctx, w.Tx, w.Cmd.Actor, true)
	if err != nil {
		return 0, err
	}
	state := rewarddb.ClaimAvailable
	if available, queued := countOpen(open); queued > 0 || available >= rules.Capacity() {
		state = rewarddb.ClaimDelivering
	}
	seq, err := rewarddb.NextSeq(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return 0, err
	}
	id := int64(w.IDs.Next())
	if err := rewarddb.InsertClaim(ctx, w.Tx, rewarddb.Claim{ID: id, Character: w.Cmd.Actor, Entitlement: entitlement,
		Seq: seq, State: state, SourceNameKey: nameKey, Grants: grants}, w.Now); err != nil {
		return 0, err
	}
	return id, nil
}

// newStore is the item store of a command's transaction.
func newStore(w *tx.Work) *itemdb.Store { return itemdb.New(w.Tx) }

// countOpen counts the AVAILABLE and the DELIVERING entries.
func countOpen(open []rewarddb.Claim) (available, queued int) {
	for _, c := range open {
		if c.State == rewarddb.ClaimAvailable {
			available++
		} else {
			queued++
		}
	}
	return available, queued
}
