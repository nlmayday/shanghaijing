package gmapi

import (
	"strconv"
	"strings"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Engineering safety bounds for GM input (overflow and abuse guards, not
// gameplay values; gameplay caps still apply in the attribute recompute).
// The spawn count and the spawn tuning bounds are configuration
// (world_runtime.gm_spawn_*), checked by the world (P1-S07).
const (
	maxStatValue    = 1_000_000_000_000
	maxDummyValue   = 1_000_000_000_000
	maxIDText       = 64
	maxSkillIDCount = 64
)

func (s *DebugServer) buildRoutes() map[string]handler {
	routes := s.worldRoutes()
	if s.cfg.Bots != nil {
		routes["ProvisionBotAccounts"] = unary(func() *pb.ProvisionBotAccountsRequest { return &pb.ProvisionBotAccountsRequest{} },
			checkProvisionBots, s.provisionBots)
	}
	if s.cfg.Grants != nil {
		routes["GrantTestItems"] = unary(func() *pb.GrantTestItemsRequest { return &pb.GrantTestItemsRequest{} },
			checkGrant, s.cfg.Grants.GrantTestItems)
	}
	if s.cfg.RealmNodes != nil {
		routes[RealmNodeMethod] = s.setTestRealmNode
	}
	if s.cfg.TestRename != nil {
		routes[TestRenameMethod] = s.renameTestCharacters
	}
	if s.cfg.Announcements != nil {
		s.announcementRoutes(routes)
	}
	s.d09Routes(routes)
	s.rangeCaseRoutes(routes)
	s.rangeRoutes(routes)
	s.runCaseRoute(routes)
	return routes
}

func (s *DebugServer) worldRoutes() map[string]handler {
	w := s.cfg.World
	return map[string]handler{
		"SpawnMonster":       unary(func() *pb.SpawnMonsterRequest { return &pb.SpawnMonsterRequest{} }, checkSpawn, w.SpawnMonster),
		"DespawnEntity":      unary(func() *pb.DespawnEntityRequest { return &pb.DespawnEntityRequest{} }, checkDespawn, w.DespawnEntity),
		"PlaceDummy":         unary(func() *pb.PlaceDummyRequest { return &pb.PlaceDummyRequest{} }, checkDummy, w.PlaceDummy),
		"SetAttributes":      unary(func() *pb.SetAttributesRequest { return &pb.SetAttributesRequest{} }, checkSetAttributes, w.SetAttributes),
		"Teleport":           unary(func() *pb.TeleportRequest { return &pb.TeleportRequest{} }, checkTeleport, w.Teleport),
		"ClearCooldowns":     unary(func() *pb.ClearCooldownsRequest { return &pb.ClearCooldownsRequest{} }, targetOf[*pb.ClearCooldownsRequest], w.ClearCooldowns),
		"SetInvincible":      unary(func() *pb.SetInvincibleRequest { return &pb.SetInvincibleRequest{} }, targetOf[*pb.SetInvincibleRequest], w.SetInvincible),
		"UnlockSkills":       unary(func() *pb.UnlockSkillsRequest { return &pb.UnlockSkillsRequest{} }, checkUnlock, w.UnlockSkills),
		"SwitchManual":       unary(func() *pb.SwitchManualRequest { return &pb.SwitchManualRequest{} }, checkSwitch, w.SwitchManual),
		"OpenRange":          unary(func() *pb.OpenRangeRequest { return &pb.OpenRangeRequest{} }, checkOpenRange, w.OpenRange),
		"CloseRange":         unary(func() *pb.CloseRangeRequest { return &pb.CloseRangeRequest{} }, checkCloseRange, w.CloseRange),
		"SetSpawnTuning":     unary(func() *pb.SetSpawnTuningRequest { return &pb.SetSpawnTuningRequest{} }, checkSpawnTuning, w.SetSpawnTuning),
		"SubscribeCombatLog": s.subscribeCombatLog,
		"GetDamagePerSecond": s.damagePerSecond,
	}
}

func invalid(format string, args ...any) error {
	return port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, format, args...)
}

func idText(v string) bool { return v != "" && len(v) <= maxIDText }

// describeTarget checks a GmTarget and returns its ops text
// ("character:<id>" or "entity:<instance>/<id>").
func describeTarget(t *pb.GmTarget) (string, error) {
	if e := t.GetEntity(); e != nil {
		if !idText(e.GetMapInstanceId()) || e.GetEntityId() == 0 {
			return "", invalid("entity target needs map_instance_id and entity_id")
		}
		return "entity:" + e.GetMapInstanceId() + "/" + strconv.FormatUint(e.GetEntityId(), 10), nil
	}
	id, err := strconv.ParseInt(t.GetCharacterId(), 10, 64)
	if err != nil || id <= 0 {
		return "", invalid("target needs a character_id or an entity")
	}
	return "character:" + t.GetCharacterId(), nil
}

type targeted interface{ GetTarget() *pb.GmTarget }

func targetOf[R targeted](r R) (string, error) { return describeTarget(r.GetTarget()) }

func instanceText(id string) (string, error) {
	if !idText(id) {
		return "", invalid("map_instance_id is required")
	}
	return "instance:" + id, nil
}

func checkSpawn(r *pb.SpawnMonsterRequest) (string, error) {
	t, err := instanceText(r.GetMapInstanceId())
	if err != nil {
		return t, err
	}
	switch {
	case !idText(r.GetTemplateId()):
		return t, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, "template_id is required")
	case r.GetCount() == 0:
		return t, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "count must be at least 1")
	case r.GetPosition() == nil:
		return t, invalid("position is required")
	}
	return t, nil
}

// checkSpawnTuning needs an instance and a pool; the bounds are the
// world's (configuration, P1-S07).
func checkSpawnTuning(r *pb.SetSpawnTuningRequest) (string, error) {
	t, err := instanceText(r.GetMapInstanceId())
	if err != nil {
		return t, err
	}
	if !idText(r.GetPoolId()) {
		return t, invalid("pool_id is required")
	}
	return t + " pool:" + r.GetPoolId(), nil
}

// checkDespawn needs an instance and an entity; the ops target is the
// entity (ISS-411①).
func checkDespawn(r *pb.DespawnEntityRequest) (string, error) {
	return describeTarget(&pb.GmTarget{Target: &pb.GmTarget_Entity{Entity: &pb.GmEntityInInstance{
		MapInstanceId: r.GetMapInstanceId(), EntityId: r.GetEntityId()}}})
}

func checkDummy(r *pb.PlaceDummyRequest) (string, error) {
	t, err := instanceText(r.GetMapInstanceId())
	if err != nil {
		return t, err
	}
	if r.GetPosition() == nil {
		return t, invalid("position is required")
	}
	if r.GetHpMax() <= 0 || r.GetHpMax() > maxDummyValue || r.GetDefense() < 0 || r.GetDefense() > maxDummyValue {
		return t, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "hp_max 1..%d, defense 0..%d", maxDummyValue, maxDummyValue)
	}
	// template_id is optional (总指挥 2026-12-31 ②); the world refuses an
	// unknown or draft template.
	if id := r.GetTemplateId(); id != "" {
		if !idText(id) {
			return t, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, "template_id too long")
		}
		t += " template:" + id
	}
	return t, nil
}

var statDictionary = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range attr.AllStats() {
		m[string(s)] = true
	}
	return m
}()

// baseStatList names the settable stats for a refusal's detail.
var baseStatList = func() string {
	ids := make([]string, 0, len(attr.AllStats()))
	for _, s := range attr.AllStats() {
		ids = append(ids, string(s))
	}
	return strings.Join(ids, ", ")
}()

// unknownStat is the refusal of a stat GM cannot set. GM sets base stats
// only (总指挥 2026-12-30): a derived stat such as ATK_AVG (from ATK_MIN and
// ATK_MAX) is never set directly, so the panel cannot show an average that
// disagrees with its range.
func unknownStat(id string) error {
	if id == string(attr.StatAtkAverage) {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_GM_STAT_UNKNOWN,
			"stat %q is derived and cannot be set: give ATK_MIN and ATK_MAX the same value instead", id)
	}
	return port.Errorf(pb.ErrorCode_ERROR_CODE_GM_STAT_UNKNOWN, "stat %q is not a base stat; settable: %s", id, baseStatList)
}

// checkSetAttributes accepts only stat IDs of the attribute dictionary
// (02_requirements/05 §2.1, attr.AllStats) and values in the safety range.
func checkSetAttributes(r *pb.SetAttributesRequest) (string, error) {
	t, err := describeTarget(r.GetTarget())
	if err != nil {
		return t, err
	}
	seen := map[string]bool{}
	for _, o := range r.GetOverrides() {
		switch {
		case !statDictionary[o.GetStatId()]:
			return t, unknownStat(o.GetStatId())
		case seen[o.GetStatId()]:
			return t, invalid("stat %q given twice", o.GetStatId())
		case o.GetValue() < 0 || o.GetValue() > maxStatValue:
			return t, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "stat %s value %d outside 0..%d", o.GetStatId(), o.GetValue(), int64(maxStatValue))
		}
		seen[o.GetStatId()] = true
	}
	if len(r.GetOverrides()) == 0 && !r.GetReplaceAll() {
		return t, invalid("overrides are empty")
	}
	return t, nil
}

func checkTeleport(r *pb.TeleportRequest) (string, error) {
	t, err := describeTarget(r.GetTarget())
	if err != nil {
		return t, err
	}
	if r.GetPosition() == nil {
		return t, invalid("position is required")
	}
	if id := r.GetMapInstanceId(); id != "" && len(id) > maxIDText {
		return t, invalid("map_instance_id too long")
	}
	return t, nil
}

func checkUnlock(r *pb.UnlockSkillsRequest) (string, error) {
	t, err := describeTarget(r.GetTarget())
	if err != nil {
		return t, err
	}
	n := len(r.GetSkillIds())
	if (!r.GetUnlockAll() && n == 0) || n > maxSkillIDCount {
		return t, invalid("unlock_all or 1..%d skill_ids", maxSkillIDCount)
	}
	for _, id := range r.GetSkillIds() {
		if !idText(id) {
			return t, invalid("skill_ids has an empty or long ID")
		}
	}
	return t, nil
}

func checkSwitch(r *pb.SwitchManualRequest) (string, error) {
	t, err := describeTarget(r.GetTarget())
	if err != nil {
		return t, err
	}
	if !idText(r.GetManualId()) {
		return t, invalid("manual_id is required")
	}
	return t, nil
}

func checkOpenRange(r *pb.OpenRangeRequest) (string, error) {
	if len(r.GetMapId()) > maxIDText {
		return "-", invalid("map_id too long")
	}
	if r.GetMapId() == "" {
		return "range:default", nil
	}
	return "range:" + r.GetMapId(), nil
}

func checkCloseRange(r *pb.CloseRangeRequest) (string, error) {
	return instanceText(r.GetMapInstanceId())
}
