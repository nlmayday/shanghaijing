// 境界命令（B09）：突破只带目标节点；修为是否够、开关是否开着由服务端判定（拒绝码 REALM_BREAKTHROUGH_DISABLED、
// CULTIVATION_INSUFFICIENT、ASSET_STALE_VERSION），客户端不预判。
import { create } from "@bufbuild/protobuf";
import { ManualSwitchSchema, RealmBreakthroughSchema, SkillLoadoutSetSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";

export function breakthroughSpec(targetNode: number): AssetCommandSpec {
  const body = { case: "realmBreakthrough", value: create(RealmBreakthroughSchema, { targetNode }) } as const;
  return assetCommandSpec(`breakthrough:${targetNode}`, AssetOperation.REALM_BREAKTHROUGH, [], body, []);
}

/** 功法切换（P2-A09）：只带功法 ID；安全区、战斗、引导、冷却、费用都由服务端判定（拒绝码 WORLD_NOT_IN_SAFE_ZONE、WORLD_IN_COMBAT、WORLD_CHANNELING、REALM_MANUAL_SWITCH_COOLDOWN 等）。 */
export function manualSwitchSpec(manualId: string): AssetCommandSpec {
  const body = { case: "manualSwitch", value: create(ManualSwitchSchema, { manualId }) } as const;
  return assetCommandSpec(`manual-switch:${manualId}`, AssetOperation.MANUAL_SWITCH, [], body, []);
}

/** 技能装配（P2-A09）：按槽位顺序整份给出，空槽为空串；违反装配规则回 SKILL_LOADOUT_INVALID。 */
export function skillLoadoutSpec(slots: readonly (string | null)[]): AssetCommandSpec {
  const equippedSkillIds = slots.map((s) => s ?? "");
  const body = { case: "skillLoadoutSet", value: create(SkillLoadoutSetSchema, { equippedSkillIds }) } as const;
  return assetCommandSpec(`skill-loadout:${equippedSkillIds.join(",")}`, AssetOperation.SKILL_LOADOUT_SET, [], body, []);
}
