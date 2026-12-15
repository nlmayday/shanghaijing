package settings

import (
	"context"
	"fmt"
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/settingsdb"
)

// ViewReader reads a character's asset view (persist/assetview).
type ViewReader interface {
	ReadView(ctx context.Context, character, account int64, kinds []pb.AssetViewKind) (*pb.AssetViewSync, error)
}

// Views adds the SETTINGS and HOTBAR kinds to a base reader. They are read
// after the base kinds, outside the base's snapshot: they share no row
// with the asset kinds.
type Views struct {
	base ViewReader
	db   settingsdb.Querier
	d    Deps
}

// NewViews wraps base.
func NewViews(base ViewReader, db settingsdb.Querier, d Deps) *Views {
	return &Views{base: base, db: db, d: d}
}

var ownKinds = []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_SETTINGS, pb.AssetViewKind_ASSET_VIEW_KIND_HOTBAR}

// ReadView implements commitpool.Views: the requested kinds (empty: all).
func (v *Views) ReadView(ctx context.Context, character, account int64, kinds []pb.AssetViewKind) (*pb.AssetViewSync, error) {
	want := func(k pb.AssetViewKind) bool { return len(kinds) == 0 || slices.Contains(kinds, k) }
	baseKinds := slices.DeleteFunc(slices.Clone(kinds), func(k pb.AssetViewKind) bool { return slices.Contains(ownKinds, k) })
	out := &pb.AssetViewSync{Full: true}
	if len(kinds) == 0 || len(baseKinds) > 0 {
		var err error
		if out, err = v.base.ReadView(ctx, character, account, baseKinds); err != nil {
			return nil, err
		}
	}
	if want(pb.AssetViewKind_ASSET_VIEW_KIND_SETTINGS) {
		row, err := settingsdb.ReadSettings(ctx, v.db, account)
		if err != nil {
			return nil, err
		}
		s, err := v.d.load(row)
		if err != nil {
			return nil, fmt.Errorf("settings: view of %d: %w", account, err)
		}
		out.Settings = v.d.view(s)
		out.KindsIncluded = append(out.KindsIncluded, pb.AssetViewKind_ASSET_VIEW_KIND_SETTINGS)
	}
	if want(pb.AssetViewKind_ASSET_VIEW_KIND_HOTBAR) {
		h, err := settingsdb.ReadHotbar(ctx, v.db, character)
		if err != nil {
			return nil, err
		}
		slots, err := v.d.loadHotbar(h)
		if err != nil {
			return nil, fmt.Errorf("settings: view of %d: %w", character, err)
		}
		out.Hotbar = v.d.hotbarView(slots, h.Version)
		out.KindsIncluded = append(out.KindsIncluded, pb.AssetViewKind_ASSET_VIEW_KIND_HOTBAR)
	}
	return out, nil
}
