package bind

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// NPC shops (P2-B10; npc/offers, npc/shops, npc/npcs; 02_requirements/24
// §2, §3, §9, §11 shop_offer). The price is computed per request by
// econ.ShopUnitPrice from BaseCost and Radicand; binding only resolves the
// inputs.
const (
	OffersTable = "npc/offers"
	NPCsTable   = "npc/npcs"

	serviceShop = "SHOP"

	rSourceItemTier   = "ITEM_REALM_TIER"
	rSourceShopRegion = "SHOP_REGION"

	bindingOnPurchase = "CHARACTER_ON_PURCHASE"
	bindingUnbound    = "UNBOUND"
)

// Tier sources of a SHOP service (npc/shops tier_source; ISS-300③, 总指挥
// 2026-12-14): which potion tiers the shop sells.
const (
	// TierRegion: every tier up to the offer's max_realm_tier.
	TierRegion = "REGION"
	// TierActivatedLandmarks: up to the tier of the highest region among
	// the character's activated waystones, tier 1 without any (24 §4 山海城
	// 药铺).
	TierActivatedLandmarks = "ACTIVATED_LANDMARKS"
)

// ShopOffer is one bound offer.
type ShopOffer struct {
	ID, ShopID, TemplateID string
	NameKey                string // the item template's display_name_key
	IconAssetID            string // the item template's icon_asset_id; "" when unset
	Version                int64
	Currency               string // eco/currencies row ID
	BaseCost               int64
	// Radicand is r² of the price multiplier: the item's own realm tier for
	// ITEM_REALM_TIER (ItemTier), else the shop's region (24 §2).
	Radicand num.RealmRadicand
	ItemTier bool
	// RealmTier and MaxRealmTier are set for ITEM_REALM_TIER offers: the
	// potion's tier and the highest tier the shop sells.
	RealmTier, MaxRealmTier int
	// Bound: CHARACTER_ON_PURCHASE (the delivered stack is bound to the
	// buyer); otherwise UNBOUND.
	Bound bool
	// Stock (when HasStock) is the server-wide quantity per reset period
	// (permanent without a reset).
	Stock    int64
	HasStock bool
	// Limit (when HasLimit) is the purchase limit per LimitScope owner and
	// reset period.
	Limit      int64
	HasLimit   bool
	LimitScope string // CHARACTER or ACCOUNT
	Reset      string // BUSINESS_DAY, BUSINESS_WEEK, or empty (never resets)
	// BuybackEligible is the offer's buyback flag (24 §7; P2-B11).
	BuybackEligible bool
	StackLimit      int64 // the template's single-slot limit
}

// Shop is one SHOP service and the offers it sells, in configuration order.
type Shop struct {
	ID, NPC string
	// Region is the shop NPC's region (the neutral hub for 山海城, which
	// has no realm; ISS-300③).
	Region string
	// TierSource is TierRegion or TierActivatedLandmarks.
	TierSource string
	Offers     []string
	// UndoWindow is how long after a purchase the quick undo is allowed
	// (purchase_undo_window_ms_ref, 24 §8.1).
	UndoWindow time.Duration
}

// ByLandmarks reports whether the shop's tiers follow the character's
// activated waystones.
func (s Shop) ByLandmarks() bool { return s.TierSource == TierActivatedLandmarks }

// Shops is the bound shop configuration.
type Shops struct {
	shops   map[string]Shop
	offers  map[string]ShopOffer
	mapTier map[string]int
	icons   map[string]string // template ID -> icon_asset_id (item and equipment templates)
	names   map[string]string // template ID -> display_name_key (item and equipment templates)
}

// Icon returns a template's configured icon_asset_id (item or equipment
// template), or "" when it has none or is unknown.
func (s Shops) Icon(templateID string) string { return s.icons[templateID] }

// NameKey returns a template's display_name_key (item or equipment
// template), or "" when it is unknown.
func (s Shops) NameKey(templateID string) string { return s.names[templateID] }

// Shop returns a SHOP service by ID.
func (s Shops) Shop(id string) (Shop, bool) {
	sh, ok := s.shops[id]
	return sh, ok
}

// Offer returns an offer by ID.
func (s Shops) Offer(id string) (ShopOffer, bool) {
	o, ok := s.offers[id]
	return o, ok
}

// OfferIDs lists every offer ID, sorted.
func (s Shops) OfferIDs() []string {
	return slices.Sorted(maps.Keys(s.offers))
}

// Offers lists a shop's offers in configuration order.
func (s Shops) Offers(shopID string) []ShopOffer {
	sh := s.shops[shopID]
	out := make([]ShopOffer, 0, len(sh.Offers))
	for _, id := range sh.Offers {
		out = append(out, s.offers[id])
	}
	return out
}

// MapTier is the realm order of a map's region (1 炼气 … 5 化神); 0 for a
// map in the hub (the city, no realm), without region, or unknown.
func (s Shops) MapTier(mapID string) int { return s.mapTier[mapID] }

type shopRefs struct {
	regionRealm map[string]string
	realmRad    map[string]num.RealmRadicand
	tierRad     map[int]num.RealmRadicand
	realmOrder  map[string]int
	currencies  map[string]string // currency_id code → row id
	templates   map[string]map[string]any
	res         Resolver
}

// BindShops binds npc/offers with the services, NPCs, item templates,
// currencies, maps, regions and realms they refer to. Any malformed row
// fails the whole table.
func BindShops(src Source) (Shops, error) {
	refs, err := loadShopRefs(src)
	if err != nil {
		return Shops{}, err
	}
	out := Shops{shops: map[string]Shop{}, offers: map[string]ShopOffer{}, mapTier: map[string]int{},
		icons: templateIcons(src), names: templateNames(src)}
	for _, row := range src.ActiveRows("world/maps") {
		out.mapTier[asString(row["map_id"])] = refs.realmOrder[refs.regionRealm[asString(row["region_id"])]]
	}
	if err := out.bindServices(src, refs); err != nil {
		return Shops{}, err
	}
	for _, row := range src.ActiveRows(OffersTable) {
		o, err := out.offer(refs, row)
		if err != nil {
			return Shops{}, fmt.Errorf("bind %s %q: %w", OffersTable, asString(row["offer_id"]), err)
		}
		out.offers[o.ID] = o
		sh := out.shops[o.ShopID]
		sh.Offers = append(sh.Offers, o.ID)
		out.shops[o.ShopID] = sh
	}
	for id, sh := range out.shops {
		if len(sh.Offers) > 0 && sh.NPC == "" {
			return Shops{}, fmt.Errorf("bind shops: SHOP service %q has offers but no NPC offers it", id)
		}
	}
	return out, nil
}

// templateIcons maps every item and equipment template to its configured
// icon_asset_id; templates without one are absent.
func templateIcons(src Source) map[string]string {
	out := map[string]string{}
	for _, table := range []string{"item/item_templates", "item/equipment_templates"} {
		for _, row := range src.ActiveRows(table) {
			if icon := asString(row["icon_asset_id"]); icon != "" {
				out[asString(row["template_id"])] = icon
			}
		}
	}
	return out
}

// templateNames maps item and equipment template IDs to their display_name_key.
func templateNames(src Source) map[string]string {
	out := map[string]string{}
	for _, table := range []string{"item/item_templates", "item/equipment_templates"} {
		for _, row := range src.ActiveRows(table) {
			if key := asString(row["display_name_key"]); key != "" {
				out[asString(row["template_id"])] = key
			}
		}
	}
	return out
}

func loadShopRefs(src Source) (shopRefs, error) {
	refs := shopRefs{regionRealm: map[string]string{}, realmRad: map[string]num.RealmRadicand{},
		tierRad: map[int]num.RealmRadicand{}, realmOrder: map[string]int{}, currencies: map[string]string{},
		templates: map[string]map[string]any{}, res: Resolver{Src: src}}
	for _, row := range src.ActiveRows("world/regions") {
		refs.regionRealm[asString(row["id"])] = asString(row["region_realm"])
	}
	for _, row := range src.ActiveRows("realm/realms") {
		rad, err := radicandOf(intOf(row, "r_ratio_fp"))
		if err != nil {
			return refs, fmt.Errorf("bind shops: realm/realms %s: %w", asString(row["id"]), err)
		}
		id, order := asString(row["id"]), int(intOf(row, "realm_order"))
		refs.realmRad[id], refs.realmOrder[id], refs.tierRad[order] = rad, order, rad
	}
	for _, row := range src.ActiveRows("eco/currencies") {
		refs.currencies[asString(row["currency_id"])] = asString(row["id"])
	}
	for _, row := range src.ActiveRows("item/item_templates") {
		refs.templates[asString(row["template_id"])] = row
	}
	return refs, nil
}

// bindServices reads the SHOP services, their undo window and the NPC
// that offers each (its region prices the SHOP_REGION offers).
func (s Shops) bindServices(src Source, refs shopRefs) error {
	for _, row := range src.ActiveRows(ServicesTable) {
		if asString(row["type"]) != serviceShop {
			continue
		}
		id := asString(row["service_id"])
		ms, err := refs.res.Int(asString(row["purchase_undo_window_ms_ref"]))
		if err != nil || ms <= 0 {
			return fmt.Errorf("bind shops: %s %q: purchase undo window: %d %v", ServicesTable, id, ms, err)
		}
		ts := asString(row["tier_source"])
		if ts != TierRegion && ts != TierActivatedLandmarks {
			return fmt.Errorf("bind shops: %s %q: tier_source %q, want %s or %s", ServicesTable, id, ts,
				TierRegion, TierActivatedLandmarks)
		}
		s.shops[id] = Shop{ID: id, TierSource: ts, UndoWindow: time.Duration(ms) * time.Millisecond}
	}
	for _, row := range src.ActiveRows(NPCsTable) {
		for _, v := range asList(row["service_ids"]) {
			sh, ok := s.shops[asString(v)]
			if !ok {
				continue
			}
			if sh.NPC != "" {
				return fmt.Errorf("bind shops: SHOP service %q is offered by two NPCs", sh.ID)
			}
			sh.NPC, sh.Region = asString(row["npc_id"]), asString(row["region"])
			s.shops[sh.ID] = sh
		}
	}
	return nil
}

func (s Shops) offer(refs shopRefs, row map[string]any) (ShopOffer, error) {
	o := ShopOffer{ID: asString(row["offer_id"]), ShopID: asString(row["shop_id"]), TemplateID: asString(row["item_id"]),
		Version: intOf(row, "offer_version"), BaseCost: intOf(row, "base_price"), LimitScope: asString(row["limit_scope"]),
		Reset: asString(row["reset"])}
	o.BuybackEligible, _ = row["buyback_eligible"].(bool)
	sh, ok := s.shops[o.ShopID]
	switch {
	case o.ID == "" || o.Version <= 0 || o.BaseCost < 0:
		return o, errors.New("needs offer_id, a positive offer_version and a non-negative base_price")
	case !ok:
		return o, fmt.Errorf("shop_id %q is not a SHOP row of %s", o.ShopID, ServicesTable)
	}
	tpl, ok := refs.templates[o.TemplateID]
	if !ok {
		return o, fmt.Errorf("item_id %q is not an item/item_templates row", o.TemplateID)
	}
	o.NameKey, o.StackLimit = asString(tpl["display_name_key"]), intOf(tpl, "stack_limit_count")
	o.IconAssetID = asString(tpl["icon_asset_id"])
	if o.StackLimit <= 0 {
		return o, fmt.Errorf("item_id %q has no stack_limit_count", o.TemplateID)
	}
	if o.Currency = refs.currencies[asString(row["currency"])]; o.Currency == "" {
		return o, fmt.Errorf("currency %q is not an eco/currencies currency_id", asString(row["currency"]))
	}
	if err := o.bindBinding(asString(row["binding"])); err != nil {
		return o, err
	}
	if err := o.bindLimits(row); err != nil {
		return o, err
	}
	return o, o.bindPrice(refs, sh, row, tpl)
}

func (o *ShopOffer) bindBinding(b string) error {
	switch b {
	case bindingOnPurchase:
		o.Bound = true
	case bindingUnbound:
	default:
		return fmt.Errorf("binding %q", b)
	}
	return nil
}

func (o *ShopOffer) bindLimits(row map[string]any) error {
	if n, ok := row["stock"].(int64); ok {
		o.Stock, o.HasStock = n, true
	}
	if n, ok := row["limit"].(int64); ok {
		o.Limit, o.HasLimit = n, true
	}
	switch {
	case o.HasStock && o.Stock < 0, o.HasLimit && o.Limit <= 0:
		return fmt.Errorf("stock %d, limit %d", o.Stock, o.Limit)
	case o.HasLimit && !slices.Contains([]string{"CHARACTER", "ACCOUNT"}, o.LimitScope):
		return fmt.Errorf("limit without limit_scope CHARACTER or ACCOUNT (got %q)", o.LimitScope)
	case !slices.Contains([]string{"", "BUSINESS_DAY", "BUSINESS_WEEK"}, o.Reset):
		return fmt.Errorf("reset %q", o.Reset)
	}
	return nil
}

// bindPrice resolves the multiplier: ITEM_REALM_TIER reads the item's own
// tier (the offer's realm_tier must match the template's), SHOP_REGION the
// shop NPC's region realm, which the city's hub does not have (24 §4: the
// city sells no region goods).
func (o *ShopOffer) bindPrice(refs shopRefs, sh Shop, row, tpl map[string]any) error {
	switch asString(row["r_source"]) {
	case rSourceItemTier:
		o.ItemTier, o.RealmTier, o.MaxRealmTier = true, int(intOf(row, "realm_tier")), int(intOf(row, "max_realm_tier"))
		if itemTier := int(intOf(tpl, "realm_tier")); itemTier == 0 || itemTier != o.RealmTier {
			return fmt.Errorf("realm_tier %d differs from item %q realm_tier %d", o.RealmTier, o.TemplateID, itemTier)
		}
		if o.MaxRealmTier < o.RealmTier {
			return fmt.Errorf("max_realm_tier %d below realm_tier %d", o.MaxRealmTier, o.RealmTier)
		}
		rad, ok := refs.tierRad[o.RealmTier]
		if !ok {
			return fmt.Errorf("realm_tier %d is no realm/realms realm_order", o.RealmTier)
		}
		o.Radicand = rad
	case rSourceShopRegion:
		rad, ok := refs.realmRad[refs.regionRealm[sh.Region]]
		if !ok {
			return fmt.Errorf("SHOP_REGION offer in shop %q whose NPC region %q has no region_realm", sh.ID, sh.Region)
		}
		o.Radicand = rad
	default:
		return fmt.Errorf("r_source %q", asString(row["r_source"]))
	}
	return nil
}
