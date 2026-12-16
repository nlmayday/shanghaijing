package bind

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Region teleport routes (P2-B12; npc/transport, 02_requirements/24 §6,
// §11 transport_route). The fee is computed per request by econ.TeleportFee
// from BaseCost and Radicand; binding only resolves the inputs.
const (
	TransportTable  = "npc/transport"
	RiskLevelsTable = "world/risk_levels"
	// ServicesTable holds the NPC services; a TRANSPORT row lists the routes
	// it offers in route_ids (ISS-280⑤).
	ServicesTable = "npc/shops"

	serviceTransport = "TRANSPORT"

	rSourceRegion   = "DESTINATION_REGION"
	rSourceFixedOne = "FIXED_ONE"
)

// TransportRoute is one bound route.
type TransportRoute struct {
	ID, NameKey         string
	Origin, Destination string // world/maps IDs
	// Region is the destination map's region (empty for the city hub,
	// which is no region).
	Region string
	// DiscoveryRequired: the destination camp's waystone Landmark must be
	// activated by the character (24 §6.1).
	DiscoveryRequired bool
	Landmark          string
	// BaseCost is the resolved cost parameter; Radicand the multiplier r²
	// of r_source (FIXED_ONE: 1, whatever the character's realm, NS-13).
	BaseCost int64
	Radicand num.RealmRadicand
	Currency string // eco/currencies row ID
	Risk     string // world/risk_levels row ID
	Spawn    string // spawn point ID on the destination map
	// Open is the row's open switch (DEC-173; a placeholder, the design has
	// no "not open" rule): true when absent. A route not open is listed as
	// NOT_OPEN and refused with TELEPORT_NOT_OPEN.
	Open bool
}

// Transport is the bound route table and the routes each TRANSPORT service
// offers.
type Transport struct {
	routes   map[string]TransportRoute
	services map[string][]string
}

// Route returns a route by ID (Teleport.destination_id).
func (t Transport) Route(id string) (TransportRoute, bool) {
	r, ok := t.routes[id]
	return r, ok
}

// Service lists the routes a TRANSPORT service offers, in its route_ids
// order. ok is false for an unknown or non-TRANSPORT service.
func (t Transport) Service(serviceID string) ([]TransportRoute, bool) {
	ids, ok := t.services[serviceID]
	if !ok {
		return nil, false
	}
	out := make([]TransportRoute, 0, len(ids))
	for _, id := range ids {
		out = append(out, t.routes[id])
	}
	return out, true
}

// transportRefs are the tables a route refers to.
type transportRefs struct {
	mapRegion   map[string]string
	regionRealm map[string]string
	realmRad    map[string]num.RealmRadicand
	risks       map[string]bool
	res         Resolver
}

// BindTransport binds npc/transport with the maps, regions, realms and risk
// levels it refers to. Any malformed row fails the whole table.
func BindTransport(src Source) (Transport, error) {
	refs, err := loadTransportRefs(src)
	if err != nil {
		return Transport{}, err
	}
	out := Transport{routes: map[string]TransportRoute{}, services: map[string][]string{}}
	for _, row := range src.ActiveRows(TransportTable) {
		r, err := refs.route(row)
		if err != nil {
			return Transport{}, fmt.Errorf("bind %s %q: %w", TransportTable, asString(row["id"]), err)
		}
		out.routes[r.ID] = r
	}
	for _, row := range src.ActiveRows(ServicesTable) {
		if asString(row["type"]) != serviceTransport {
			continue
		}
		id := asString(row["service_id"])
		ids, err := out.serviceRoutes(row)
		if err != nil {
			return Transport{}, fmt.Errorf("bind transport: %s %q: %w", ServicesTable, id, err)
		}
		out.services[id] = ids
	}
	return out, nil
}

// serviceRoutes reads a TRANSPORT service's route_ids: required, non-empty,
// each a bound route. There is no fallback to listing every route.
func (t Transport) serviceRoutes(row map[string]any) ([]string, error) {
	raw, _ := row["route_ids"].([]any)
	if len(raw) == 0 {
		return nil, errors.New("TRANSPORT service needs route_ids")
	}
	ids := make([]string, 0, len(raw))
	for _, v := range raw {
		id := asString(v)
		if _, ok := t.routes[id]; !ok {
			return nil, fmt.Errorf("route_ids: %q is not a %s row", id, TransportTable)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func loadTransportRefs(src Source) (transportRefs, error) {
	refs := transportRefs{mapRegion: map[string]string{}, regionRealm: map[string]string{},
		realmRad: map[string]num.RealmRadicand{}, risks: map[string]bool{}, res: Resolver{Src: src}}
	for _, row := range src.ActiveRows("world/maps") {
		refs.mapRegion[asString(row["map_id"])] = asString(row["region_id"])
	}
	for _, row := range src.ActiveRows("world/regions") {
		// The neutral hub (山海城, ISS-300③) has no realm: no region-priced
		// route can lead there.
		if hub, _ := row["hub"].(bool); hub {
			continue
		}
		refs.regionRealm[asString(row["id"])] = asString(row["region_realm"])
	}
	for _, row := range src.ActiveRows("realm/realms") {
		rad, err := radicandOf(intOf(row, "r_ratio_fp"))
		if err != nil {
			return refs, fmt.Errorf("bind transport: realm/realms %s: %w", asString(row["id"]), err)
		}
		refs.realmRad[asString(row["id"])] = rad
	}
	for _, row := range src.ActiveRows(RiskLevelsTable) {
		refs.risks[asString(row["id"])] = true
	}
	return refs, refs.checkRegions()
}

// checkRegions requires every region to name a realm/realms row, whether or
// not a route leads there (ISS-280①).
func (refs transportRefs) checkRegions() error {
	for _, id := range slices.Sorted(maps.Keys(refs.regionRealm)) {
		if _, ok := refs.realmRad[refs.regionRealm[id]]; !ok {
			return fmt.Errorf("bind transport: world/regions %q: region_realm %q is not a realm/realms row",
				id, refs.regionRealm[id])
		}
	}
	return nil
}

func (refs transportRefs) route(row map[string]any) (TransportRoute, error) {
	r := TransportRoute{ID: asString(row["id"]), NameKey: asString(row["display_name_key"]), Origin: asString(row["origin"]),
		Destination: asString(row["destination"]), Landmark: asString(row["requires_landmark_id"]),
		Currency: asString(row["currency_id"]), Risk: asString(row["risk_id"]), Spawn: asString(row["spawn_id"])}
	r.DiscoveryRequired, _ = row["discovery_required"].(bool)
	r.Open = true
	if v, ok := row["open"]; ok {
		if r.Open, ok = v.(bool); !ok {
			return r, fmt.Errorf("open %v is not a boolean", v)
		}
	}
	r.Region = refs.mapRegion[r.Destination]
	switch {
	case r.ID == "" || r.Origin == "" || r.Destination == "" || r.Spawn == "":
		return r, errors.New("needs id, origin, destination and spawn_id")
	case r.Currency == "":
		return r, errors.New("needs currency_id")
	case !refs.risks[r.Risk]:
		return r, fmt.Errorf("risk_id %q is not a %s row", r.Risk, RiskLevelsTable)
	case r.DiscoveryRequired && r.Landmark == "":
		return r, errors.New("discovery_required without requires_landmark_id")
	}
	cost, err := refs.res.Int(asString(row["cost"]))
	if err != nil || cost < 0 {
		return r, fmt.Errorf("cost: %d %v", cost, err)
	}
	r.BaseCost = cost
	r.Radicand, err = refs.radicand(asString(row["r_source"]), r)
	return r, err
}

// radicand is the multiplier of r_source: the destination region's realm,
// or 1 for FIXED_ONE (24 §6.1).
func (refs transportRefs) radicand(source string, r TransportRoute) (num.RealmRadicand, error) {
	switch source {
	case rSourceFixedOne:
		return num.RealmQiRefining, nil
	case rSourceRegion:
	default:
		return 0, fmt.Errorf("r_source %q", source)
	}
	if _, known := refs.mapRegion[r.Destination]; !known {
		return 0, fmt.Errorf("destination %q is not a world/maps row", r.Destination)
	}
	realm := refs.regionRealm[r.Region]
	rad, ok := refs.realmRad[realm]
	if !ok {
		return 0, fmt.Errorf("region %q of %s has no region_realm in realm/realms (got %q)", r.Region, r.Destination, realm)
	}
	return rad, nil
}
