package settings

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/settingsdb"
)

// checkLayout validates a layout against the configured size and the
// configured IDs; class is the character's class.
func (r Rules) checkLayout(slots []*pb.HotbarSlot, class string) pb.ErrorCode {
	taken := map[[2]uint32]bool{}
	for _, s := range slots {
		pos := [2]uint32{s.GetBar(), s.GetSlot()}
		if s.GetBar() >= uint32(r.Bars) || s.GetSlot() >= uint32(r.SlotsPerBar) || taken[pos] {
			return pb.ErrorCode_ERROR_CODE_SETTINGS_HOTBAR_SLOT_INVALID
		}
		taken[pos] = true
	}
	for _, s := range slots {
		switch e := s.GetEntry().(type) {
		case *pb.HotbarSlot_SkillId:
			if owner, ok := r.SkillClass[e.SkillId]; !ok || owner == "" || owner != class {
				return pb.ErrorCode_ERROR_CODE_SETTINGS_HOTBAR_ENTRY_INVALID
			}
		case *pb.HotbarSlot_ItemTemplateId:
			if !r.Templates[e.ItemTemplateId] {
				return pb.ErrorCode_ERROR_CODE_SETTINGS_HOTBAR_ENTRY_INVALID
			}
		default:
			return pb.ErrorCode_ERROR_CODE_SETTINGS_HOTBAR_ENTRY_INVALID
		}
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func (d Deps) writeHotbar(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	body := w.Cmd.Body.GetHotbarWrite()
	if body == nil {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	class, err := settingsdb.ClassOf(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return tx.Outcome{}, err
	}
	if code := d.Rules.checkLayout(body.GetSlots(), class); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return tx.Reject(code), nil
	}
	cur, err := settingsdb.LockHotbar(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return tx.Outcome{}, err
	}
	// A command without an expected version expects a layout never written.
	if want, _ := expected(w.Cmd.Body, TargetHotbar); want != cur.Version {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION), nil
	}
	slots := sortSlots(body.GetSlots())
	raw, err := json.Marshal(toStored(slots))
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("settings: hotbar of %d: %w", w.Cmd.Actor, err)
	}
	next := settingsdb.Hotbar{Version: cur.Version + 1, SchemaVersion: d.Migrations.hotbarVersion(), Raw: raw}
	if err := settingsdb.SaveHotbar(ctx, w.Tx, w.Cmd.Actor, next, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	return tx.Success(&pb.AssetViewSync{Hotbar: d.hotbarView(slots, next.Version)}), nil
}

func sortSlots(in []*pb.HotbarSlot) []*pb.HotbarSlot {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b *pb.HotbarSlot) int {
		return cmp.Or(cmp.Compare(a.GetBar(), b.GetBar()), cmp.Compare(a.GetSlot(), b.GetSlot()))
	})
	return out
}

func toStored(slots []*pb.HotbarSlot) []settingsdb.Slot {
	out := make([]settingsdb.Slot, 0, len(slots))
	for _, s := range slots {
		out = append(out, settingsdb.Slot{Bar: int(s.GetBar()), Slot: int(s.GetSlot()), SkillID: s.GetSkillId(),
			ItemTemplateID: s.GetItemTemplateId()})
	}
	return out
}

// loadHotbar migrates a stored layout to the current structure version and
// decodes it; slots that no longer fit the size are left out of the view.
func (d Deps) loadHotbar(h settingsdb.Hotbar) ([]*pb.HotbarSlot, error) {
	if h.Version == 0 {
		return nil, nil
	}
	raw, cur := h.Raw, d.Migrations.hotbarVersion()
	if h.SchemaVersion > cur {
		return nil, fmt.Errorf("settings: hotbar stored at version %d, newer than %d", h.SchemaVersion, cur)
	}
	for from := h.SchemaVersion; from < cur; from++ {
		step, ok := d.Migrations.Hotbar[from]
		if !ok {
			return nil, fmt.Errorf("settings: no hotbar migration from version %d", from)
		}
		var err error
		if raw, err = step(raw); err != nil {
			return nil, fmt.Errorf("settings: hotbar migration from %d: %w", from, err)
		}
	}
	var stored []settingsdb.Slot
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, fmt.Errorf("settings: hotbar layout: %w", err)
	}
	out := make([]*pb.HotbarSlot, 0, len(stored))
	for _, s := range stored {
		if s.Bar < 0 || s.Slot < 0 || s.Bar >= d.Rules.Bars || s.Slot >= d.Rules.SlotsPerBar {
			continue
		}
		p := &pb.HotbarSlot{Bar: uint32(s.Bar), Slot: uint32(s.Slot)}
		switch {
		case s.SkillID != "":
			p.Entry = &pb.HotbarSlot_SkillId{SkillId: s.SkillID}
		case s.ItemTemplateID != "":
			p.Entry = &pb.HotbarSlot_ItemTemplateId{ItemTemplateId: s.ItemTemplateID}
		default:
			continue
		}
		out = append(out, p)
	}
	return sortSlots(out), nil
}

func (d Deps) hotbarView(slots []*pb.HotbarSlot, version int64) *pb.HotbarView {
	return &pb.HotbarView{Slots: slots, Version: uint64(version), BarCount: uint32(d.Rules.Bars),
		SlotsPerBar: uint32(d.Rules.SlotsPerBar)}
}
