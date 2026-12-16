// Package npc is the service NPCs of a map (P2-A17; 02_requirements/24 §1,
// §4, §11): the npc_definition (npc/npcs) and npc_service (npc/shops)
// configuration, where each NPC stands on its map, which of its services
// this phase offers, and which service type an asset command needs its NPC
// to provide. Interaction distances and state requirements come only from
// npc_service; nothing here is a gameplay number.
package npc

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// Configuration tables (data/schema/npc).
const (
	DefinitionTable = "npc/npcs"
	ServiceTable    = "npc/shops"
)

// standMarkerType is the map marker type of an NPC stand (data/maps
// README §2.4, markers/NPC).
const standMarkerType = "NPC"

// ErrConfig marks configuration the NPCs cannot be built from.
var ErrConfig = errors.New("npc: bad configuration")

// ServiceType is npc_service.type.
type ServiceType string

// Service types (shops.schema.yaml).
const (
	Shop       ServiceType = "SHOP"
	Warehouse  ServiceType = "WAREHOUSE"
	Market     ServiceType = "MARKET"
	Forge      ServiceType = "FORGE"
	SoulRepair ServiceType = "SOUL_REPAIR"
	Transport  ServiceType = "TRANSPORT"
	Quest      ServiceType = "QUEST"
	Buyback    ServiceType = "BUYBACK"
)

var serviceTypes = map[ServiceType]pb.NpcServiceType{
	Shop: pb.NpcServiceType_NPC_SERVICE_TYPE_SHOP, Warehouse: pb.NpcServiceType_NPC_SERVICE_TYPE_WAREHOUSE,
	Market: pb.NpcServiceType_NPC_SERVICE_TYPE_MARKET, Forge: pb.NpcServiceType_NPC_SERVICE_TYPE_FORGE,
	SoulRepair: pb.NpcServiceType_NPC_SERVICE_TYPE_SOUL_REPAIR, Transport: pb.NpcServiceType_NPC_SERVICE_TYPE_TRANSPORT,
	Quest: pb.NpcServiceType_NPC_SERVICE_TYPE_QUEST, Buyback: pb.NpcServiceType_NPC_SERVICE_TYPE_BUYBACK,
}

// Proto is the type's protocol value.
func (t ServiceType) Proto() pb.NpcServiceType { return serviceTypes[t] }

// phaseOpen are the service types this phase offers (P2-D06: forging,
// the market and soul repair are not open yet and show as such).
var phaseOpen = map[ServiceType]bool{Shop: true, Warehouse: true, Buyback: true, Transport: true, Quest: true}

// Open reports whether this phase offers services of type t.
func Open(t ServiceType) bool { return phaseOpen[t] }

// Requirement is one npc_service.state_requirements entry: a state the
// character must be in to use the service.
type Requirement string

// State requirements (shops.schema.yaml).
const (
	OutOfCombat            Requirement = "OUT_OF_COMBAT"
	Alive                  Requirement = "ALIVE"
	NotChanneling          Requirement = "NOT_CHANNELING"
	NoOpenAssetTransaction Requirement = "NO_OPEN_ASSET_TRANSACTION"
	NotMapTransfer         Requirement = "NOT_MAP_TRANSFER"
)

var requirements = map[Requirement]bool{OutOfCombat: true, Alive: true, NotChanneling: true,
	NoOpenAssetTransaction: true, NotMapTransfer: true}

// Service is one npc_service row.
type Service struct {
	ID       string
	Type     ServiceType
	NameKey  string // display_name_key
	ErrorKey string // error_text
	// Distance is how near the character must be (npc_service.distance).
	Distance num.Millimetres
	Requires []Requirement
}

// Def is one npc_definition row.
type Def struct {
	ID       string
	MapID    string
	Marker   string // stand_marker_id
	Visual   string // visual_id
	Services []string
}

// Catalog is every NPC definition and service.
type Catalog struct {
	defs     []Def
	services map[string]Service
}

// Stand is an NPC placed on its map: where it stands and what it offers,
// in service_ids order.
type Stand struct {
	NPC      string
	Visual   string
	Pos      geom.Pt
	Services []Service
	// FacingMdeg is the stand marker's facing in millidegrees: the NPC spawns facing it.
	FacingMdeg uint32
}

// Reach is the farthest distance at which the stand offers a service of
// type t; false when it offers none.
func (s Stand) Reach(t ServiceType) (num.Millimetres, bool) {
	var d num.Millimetres
	found := false
	for _, sv := range s.Services {
		if sv.Type == t && (!found || sv.Distance > d) {
			d, found = sv.Distance, true
		}
	}
	return d, found
}

// Space is what a map answers about stand points (*mapdata.Map).
type Space interface {
	Marker(id string) (mapdata.Marker, bool)
	Standable(p geom.Pt) bool
}

// Stands places the NPCs of mapID on sp. A stand marker that is missing,
// not an NPC point, outside the map or on a blocker is a configuration
// error; an NPC whose stand marker is disabled (enabled: false) is not
// placed (总指挥 2026-12-08).
func (c *Catalog) Stands(mapID string, sp Space) ([]Stand, error) {
	var out []Stand
	for _, d := range c.defs {
		if d.MapID != mapID {
			continue
		}
		mk, ok := sp.Marker(d.Marker)
		if !ok || mk.Type != standMarkerType {
			return nil, fmt.Errorf("%w: NPC %s stand %s is not an NPC point of %s", ErrConfig, d.ID, d.Marker, mapID)
		}
		if !sp.Standable(mk.Center) {
			return nil, fmt.Errorf("%w: NPC %s stand %s is outside %s or on a blocker", ErrConfig, d.ID, d.Marker, mapID)
		}
		if !mk.Enabled {
			continue
		}
		st := Stand{NPC: d.ID, Visual: d.Visual, Pos: mk.Center, FacingMdeg: mk.FacingMdeg}
		for _, id := range d.Services {
			st.Services = append(st.Services, c.services[id])
		}
		out = append(out, st)
	}
	return out, nil
}

// CatalogFrom reads the npc_definition rows defs and npc_service rows
// services (active rows in scope). Every referenced service must exist and
// every type, state requirement and distance must be valid.
func CatalogFrom(defs, services []map[string]any) (*Catalog, error) {
	c := &Catalog{services: map[string]Service{}}
	for _, r := range services {
		s, err := serviceFrom(r)
		if err != nil {
			return nil, err
		}
		c.services[s.ID] = s
	}
	for _, r := range defs {
		d := Def{ID: str(r, "npc_id"), MapID: str(r, "map_id"), Marker: str(r, "stand_marker_id"), Visual: str(r, "visual_id"),
			Services: strs(r["service_ids"])}
		if d.ID == "" || d.MapID == "" || d.Marker == "" {
			return nil, fmt.Errorf("%w: NPC row %v lacks npc_id, map_id or stand_marker_id", ErrConfig, r["id"])
		}
		for _, id := range d.Services {
			if _, ok := c.services[id]; !ok {
				return nil, fmt.Errorf("%w: NPC %s service %s not found", ErrConfig, d.ID, id)
			}
		}
		c.defs = append(c.defs, d)
	}
	return c, nil
}

func serviceFrom(r map[string]any) (Service, error) {
	s := Service{ID: str(r, "service_id"), Type: ServiceType(str(r, "type")), NameKey: str(r, "display_name_key"),
		ErrorKey: str(r, "error_text")}
	if s.ID == "" {
		return Service{}, fmt.Errorf("%w: service row %v has no service_id", ErrConfig, r["id"])
	}
	if _, ok := serviceTypes[s.Type]; !ok {
		return Service{}, fmt.Errorf("%w: service %s type %q", ErrConfig, s.ID, s.Type)
	}
	mm, ok := mapsrc.MM(r["distance"])
	if !ok || mm < 0 {
		return Service{}, fmt.Errorf("%w: service %s distance %v", ErrConfig, s.ID, r["distance"])
	}
	s.Distance = num.Millimetres(mm)
	for _, q := range strs(r["state_requirements"]) {
		if !requirements[Requirement(q)] {
			return Service{}, fmt.Errorf("%w: service %s state requirement %q", ErrConfig, s.ID, q)
		}
		s.Requires = append(s.Requires, Requirement(q))
	}
	return s, nil
}

func str(r map[string]any, k string) string {
	s, _ := r[k].(string)
	return s
}

func strs(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
