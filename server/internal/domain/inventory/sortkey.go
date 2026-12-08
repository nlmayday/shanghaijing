package inventory

import (
	"cmp"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// sortKeysRef is the order ContainerSort packs a container in (placeholder,
// the design gives none: ISS-261; ACCOUNT-INVENTORY-RULES-V1).
const sortKeysRef = "param:ACCOUNT-INVENTORY-RULES-V1/sort.order_ids"

type itemCompare func(a, b instance.Item) int

// sortKeys are the keys sort.order_ids may name.
var sortKeys = map[string]itemCompare{
	"kind":         func(a, b instance.Item) int { return cmp.Compare(kindRank(a.Kind), kindRank(b.Kind)) },
	"template_id":  func(a, b instance.Item) int { return cmp.Compare(a.TemplateID, b.TemplateID) },
	"binding":      func(a, b instance.Item) int { return cmp.Compare(a.Binding, b.Binding) },
	"source_class": func(a, b instance.Item) int { return cmp.Compare(a.Source.Class, b.Source.Class) },
	"expires_at":   func(a, b instance.Item) int { return a.ExpiresAt.Compare(b.ExpiresAt) },
	"amount_desc":  func(a, b instance.Item) int { return cmp.Compare(b.Amount, a.Amount) },
}

// SortOrder builds the ContainerSort comparator from its keys, compared in
// turn; the item ID breaks every tie, so the order is total.
func SortOrder(keys []string) (func(a, b instance.Item) int, error) {
	fs := make([]itemCompare, 0, len(keys)+1)
	for _, k := range keys {
		f, ok := sortKeys[k]
		if !ok {
			return nil, fmt.Errorf("inventory: unknown sort key %q", k)
		}
		fs = append(fs, f)
	}
	fs = append(fs, func(a, b instance.Item) int { return cmp.Compare(a.ID, b.ID) })
	return func(a, b instance.Item) int {
		for _, f := range fs {
			if c := f(a, b); c != 0 {
				return c
			}
		}
		return 0
	}, nil
}

func kindRank(k instance.Kind) int {
	if k == instance.KindEquipment {
		return 0
	}
	return 1
}

// bindSortKeys reads sort.order_ids and checks every key.
func bindSortKeys(r bind.Resolver) ([]string, error) {
	v, err := r.Value(sortKeysRef)
	if err != nil {
		return nil, err
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: want a list, got %T", sortKeysRef, v)
	}
	keys := make([]string, len(list))
	for i, it := range list {
		if keys[i], ok = it.(string); !ok {
			return nil, fmt.Errorf("%s[%d]: want a string, got %T", sortKeysRef, i, it)
		}
	}
	if _, err := SortOrder(keys); err != nil {
		return nil, fmt.Errorf("%s: %w", sortKeysRef, err)
	}
	return keys, nil
}
