// HUD 的纯函数：图标资源 ID、名称文案、视图比较。
import { isResourceId, rid, type ResourceId } from "../../../assets/manifest";
import { hasCopy, lookupCopy } from "../../../i18n";
import { hasHudCopy, lookupHudCopy, th } from "../../../i18n/hud";
import type { HudDeath, HudTarget, HudView, NetLevel } from "./hud-types";

export const HUD_ICONS = {
  safeZone: rid("UI_SAFEZONE_DEFAULT_ICON_V001"),
  death: rid("UI_DEATH_DEFAULT_ICON_V001"),
  respawn: rid("UI_RESPAWN_DEFAULT_ICON_V001"),
} as const;

/** 通用占位：ID 写法不合规时用，保证调用方永远拿到合法资源 ID。 */
const FALLBACK_ICON = rid("SKL_UNKNOWN_DEFAULT_ICON_V001");

function skillIconId(rawId: string): ResourceId {
  const id = `SKL_${rawId.replace(/_/gu, "").toUpperCase()}_DEFAULT_ICON_V001`;
  return isResourceId(id) ? id : FALLBACK_ICON;
}

/** 状态图标：`SKL_<status_id 去下划线大写>_DEFAULT_ICON_V001`。 */
export const statusIconId = skillIconId;
/** 功法图标：`SKL_<manual_id 去下划线大写>_DEFAULT_ICON_V001`。 */
export const manualIconId = skillIconId;

export { realmNodeLabel } from "../../../i18n/realm";

const reportedMonsters = new Set<string>();

/** 怪物名取文案表 `loc.monster.<模板 ID>.name`；没有文案时显示模板 ID，并只上报一次。 */
/** 目标名：怪物带异种词缀时为“词缀名·怪物名”（P2-C24）；词缀名没有文案时只显示怪物名。 */
export function targetDisplayName(target: Pick<HudTarget, "kind" | "name" | "templateId" | "affixNameKey">): string {
  const { affix, base } = targetNameParts(target);
  return affix + base;
}

/** 目标名分两段：词缀前缀（含分隔点，按品阶色显示）与名字本身；词缀名没有文案时前缀为空。 */
export function targetNameParts(target: Pick<HudTarget, "kind" | "name" | "templateId" | "affixNameKey">): { readonly affix: string; readonly base: string } {
  const key = target.affixNameKey ?? "";
  return { affix: key !== "" && hasHudCopy(key) ? `${lookupHudCopy(key)}·` : "", base: baseTargetName(target) };
}

function baseTargetName(target: Pick<HudTarget, "kind" | "name" | "templateId">): string {
  if (target.kind === "player") return target.name;
  const key = target.kind === "dummy" ? "loc.monster.dummy.name" : `loc.monster.${target.templateId}.name`;
  if (hasHudCopy(key)) return lookupHudCopy(key);
  if (!reportedMonsters.has(target.templateId)) {
    reportedMonsters.add(target.templateId);
    // 走 lookup 的缺失上报通道。
    lookupHudCopy(key);
  }
  return target.templateId;
}

const reportedPoints = new Set<string>();

/** 复活点一行：服务端给了名称文案键且文案表里有，显示该名称；否则显示通用的“就近复活点”，缺文案只上报一次。 */
export function respawnPointText(nameKey: string): string {
  if (nameKey === "") return th("loc.ui.hud.death.point");
  if (hasHudCopy(nameKey)) return th("loc.ui.hud.death.point_named", { name: lookupHudCopy(nameKey) });
  // 复活点名称（loc.world.respawn.*）在主文案表里，和区域地图共用一份（实机 2026-12-25 漏查主表，一直显示“就近复活点”）。
  if (hasCopy(nameKey)) return th("loc.ui.hud.death.point_named", { name: lookupCopy(nameKey) });
  if (!reportedPoints.has(nameKey)) {
    reportedPoints.add(nameKey);
    lookupHudCopy(nameKey);
  }
  return th("loc.ui.hud.death.point");
}

/** 展示数据全是普通对象与数组：结构比较即可。 */
function sameData(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (typeof a !== "object" || typeof b !== "object" || a === null || b === null) return false;
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  const ka = Object.keys(a);
  if (ka.length !== Object.keys(b).length) return false;
  return ka.every((k) => sameData((a as Record<string, unknown>)[k], (b as Record<string, unknown>)[k]));
}

export function sameHudView(a: HudView, b: HudView): boolean {
  return sameData(a, b);
}

/** 复活按钮的状态，对应通用服务器按钮的 idle、pending、error、disabled（success 只在复活生效的一瞬，界面随即消失）。 */
export type RespawnButtonState =
  | { readonly state: "idle" }
  | { readonly state: "pending" }
  | { readonly state: "error"; readonly errorText: string }
  | { readonly state: "disabled"; readonly disabledReason: string };

export function respawnButtonOf(death: HudDeath, net: NetLevel): RespawnButtonState {
  if (net === "reconnecting" || net === "down") return { state: "disabled", disabledReason: th("loc.ui.hud.death.offline") };
  if (death.pending) return { state: "pending" };
  if (death.failure !== null) return { state: "error", errorText: death.failure };
  if (!death.canRespawn) {
    const reason = death.remainingSec > 0 ? th("loc.ui.hud.death.countdown", { seconds: death.remainingSec }) : th("loc.ui.hud.death.not_ready");
    return { state: "disabled", disabledReason: reason };
  }
  return { state: "idle" };
}

/** 技能键的网络禁用原因：重连中、已断开时不能提交技能；弱网照常可用。 */
export function skillLockReason(net: NetLevel): string | undefined {
  return net === "reconnecting" || net === "down" ? th("loc.ui.hud.skill.net_locked") : undefined;
}
