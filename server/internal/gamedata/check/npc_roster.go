package check

import (
	"fmt"
	"slices"
	"strings"
)

// Service NPC roster by content (P2-D06; ISS-398⑥, 总指挥 2026-12-30): each
// roster NPC offers exactly the service types 02_requirements/24§4 names for
// it (stage scope planned_npc_services), and every service of a type the
// stage has not built is open: false (closed_service_types). 24§4 services
// that have no service type yet (pending) keep the NPC's roster warning when
// it offers nothing else, and are noted otherwise.

// rosterServices checks the planned service lists against npc/npcs and
// npc/shops.
func (c *Context) rosterServices() []Finding {
	s := c.Scope
	var out []Finding
	if len(s.PlannedNPCServices) > 0 {
		for _, id := range s.PlannedServiceNPCs {
			if _, ok := s.PlannedNPCServices[id]; !ok {
				out = append(out, failTable(ExtraStageScope, "stage_scope", "planned_npc_services: %s is in planned_service_npcs but has no 24§4 service list", id))
			}
		}
		for _, id := range sortedKeys(s.PlannedNPCServices) {
			if !slices.Contains(s.PlannedServiceNPCs, id) {
				out = append(out, failTable(ExtraStageScope, "stage_scope", "planned_npc_services: %s is not in planned_service_npcs", id))
			}
		}
		out = append(out, c.rosterServiceTypes()...)
	}
	return append(out, c.closedServices()...)
}

// serviceTypes maps npc/shops service IDs to their type.
func (c *Context) serviceTypes() map[string]string {
	out := map[string]string{}
	for _, r := range c.rows("npc/shops") {
		out[rowID(r)] = str(r.Data, "type")
	}
	return out
}

// rosterServiceTypes compares each present roster NPC's service types with
// its 24§4 list.
func (c *Context) rosterServiceTypes() []Finding {
	types := c.serviceTypes()
	var out []Finding
	for _, r := range c.rows("npc/npcs") {
		want, ok := c.Scope.PlannedNPCServices[rowID(r)]
		if !ok {
			continue
		}
		var got []string
		for _, sid := range strs(list(r.Data, "service_ids")) {
			if t, ok := types[sid]; ok && !slices.Contains(got, t) {
				got = append(got, t)
			}
		}
		w := slices.Clone(want.Types)
		slices.Sort(got)
		slices.Sort(w)
		if !slices.Equal(got, w) {
			out = append(out, fail(ExtraStageScope, r, "/service_ids", "NPC %s offers service types %v, 02_requirements/24§4 lists %v (stage_scope planned_npc_services)", rowID(r), got, w))
		}
	}
	return out
}

// closedServices keeps every service of a closed type at open: false and
// every other service open.
func (c *Context) closedServices() []Finding {
	closed := c.Scope.ClosedServiceTypes
	if len(closed) == 0 {
		return nil
	}
	var out []Finding
	for _, r := range c.rows("npc/shops") {
		open := true
		if v, ok := r.Data["open"].(bool); ok {
			open = v
		}
		switch t := str(r.Data, "type"); {
		case slices.Contains(closed, t) && open:
			out = append(out, fail(ExtraStageScope, r, "/open", "service %s: type %s is not built this stage (closed_service_types), open must be false", rowID(r), t))
		case !slices.Contains(closed, t) && !open:
			out = append(out, fail(ExtraStageScope, r, "/open", "service %s: type %s is open this stage, open: false hides it", rowID(r), t))
		}
	}
	return out
}

// pendingNote is the roster warning's tail for an NPC whose 24§4 services
// have no service type yet.
func (c *Context) pendingNote(id string) string {
	p := c.Scope.PlannedNPCServices[id]
	if len(p.Pending) == 0 {
		return ""
	}
	return fmt.Sprintf("（24§4 所列服务尚无服务类型，待建：%s）", strings.Join(p.Pending, "、"))
}

// pendingNotes are the info lines for serving roster NPCs that also have
// 24§4 services without a service type.
func (c *Context) pendingNotes() []string {
	serving := c.countedServiceNPCIDs()
	var parts []string
	for _, id := range sortedKeys(c.Scope.PlannedNPCServices) {
		p := c.Scope.PlannedNPCServices[id]
		if len(p.Pending) > 0 && slices.Contains(serving, id) {
			parts = append(parts, fmt.Sprintf("%s（%s）", id, strings.Join(p.Pending, "、")))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("planned_npc_services：%d 个 NPC 另有 24§4 服务尚无服务类型（待建，信息，不告警）：%s", len(parts), strings.Join(parts, "；"))}
}
