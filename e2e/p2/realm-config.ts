// 从配置表读境界与背包容量的数值（P2-C16 第 18 步“容量 = 当前节点在配置里的值”，总指挥 2026-12-31），e2e 不抄数。
// 两张表的相关行都是一行一个键的写法，这里按行取，不引 YAML 依赖（同 p1/map-data.ts）。
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..");
const read = (rel: string): string => readFileSync(resolve(ROOT, "data", "config", rel), "utf8");

/** ACCOUNT-INVENTORY-RULES-V1 里 `key: {type: _count, value: …}` 的 value（数字或数字列表）。 */
function inventoryParam(key: string): number[] {
  const line = read("account/params/ACCOUNT-INVENTORY-RULES-V1.yaml").split("\n").find((l) => l.trim().startsWith(`${key}:`));
  const m = line === undefined ? null : /value:\s*(\[[^\]]*\]|\d+)/u.exec(line);
  if (m === null || m[1] === undefined) throw new Error(`背包规则里没有 ${key}`);
  return m[1].replace(/[[\]\s]/gu, "").split(",").map(Number);
}

/** 节点 n 的免费背包容量：基础格数加上不高于 n 的每个突破加成节点的加成（不含付费扩展）。 */
export function freeBagCapacity(node: number): number {
  const [base = 0] = inventoryParam("bag.base_slots_count");
  const [bonus = 0] = inventoryParam("bag.breakthrough_bonus_slots_count");
  return base + bonus * inventoryParam("bag.breakthrough_nodes_count").filter((n) => n <= node).length;
}

/** 离开节点 n 要的修为（realm_nodes.yaml 该节点的 cultivation_required）。 */
export function cultivationRequired(node: number): number {
  const lines = read("realm/realm_nodes.yaml").split("\n");
  const at = lines.findIndex((l) => l.trim() === `node_id: ${node}`);
  const line = at < 0 ? undefined : lines.slice(at).find((l) => l.trim().startsWith("cultivation_required:"));
  const v = line === undefined ? Number.NaN : Number(line.split(":")[1]);
  if (!Number.isFinite(v)) throw new Error(`realm_nodes 里没有节点 ${node} 的 cultivation_required`);
  return v;
}

/** 妖王贡献门槛（万分比，MONSTER-MONSTER-TEMPLATES-V1 contribution.min_total_bps，contribution_rules boss_contribution 引用）。 */
export function bossContributionMinBps(): number {
  const line = read("monster/params/MONSTER-MONSTER-TEMPLATES-V1.yaml").split("\n").find((l) => l.trim().startsWith("contribution.min_total_bps:"));
  const m = line === undefined ? null : /value:\s*(\d+)/u.exec(line);
  if (m === null || m[1] === undefined) throw new Error("怪物参数里没有 contribution.min_total_bps");
  return Number(m[1]);
}

/** 世界每秒几拍（WORLD-RUNTIME-V1 world_runtime.tick_hz）。 */
export function worldTickHz(): number {
  const line = read("world/params/WORLD-RUNTIME-V1.yaml").split("\n").find((l) => l.trim().startsWith("world_runtime.tick_hz:"));
  const v = line === undefined ? Number.NaN : Number(/value:\s*(\d+)/u.exec(line)?.[1]);
  if (!Number.isFinite(v)) throw new Error("WORLD-RUNTIME-V1 没有 tick_hz");
  return v;
}

/** 效果的持续毫秒（skill/effects.yaml 该效果的 duration_ms）。 */
export function effectDurationMs(effectId: string): number {
  const lines = read("skill/effects.yaml").split("\n");
  const at = lines.findIndex((l) => l.trim() === `- id: ${effectId}`);
  const line = at < 0 ? undefined : lines.slice(at + 1).find((l) => l.trim().startsWith("duration_ms:") || l.startsWith("- id:"));
  const v = line === undefined || line.startsWith("- id:") ? Number.NaN : Number(line.split(":")[1]);
  if (!Number.isFinite(v)) throw new Error(`effects.yaml 里 ${effectId} 没有 duration_ms`);
  return v;
}

/** 怪物的技能与出招动作名（monster_templates.yaml 的 skill_ids，skills.yaml 各技能的 anim；没写 anim 为空串，播默认 attack）。 */
export function monsterSkillAnims(monsterId: string): ReadonlyMap<string, string> {
  const tpl = read("monster/monster_templates.yaml").split("\n");
  const at = tpl.findIndex((l) => l.trim() === `- id: ${monsterId}`);
  const idsLine = at < 0 ? undefined : tpl.slice(at + 1).find((l) => l.trim().startsWith("skill_ids:") || l.startsWith("- id:"));
  const ids = idsLine === undefined || idsLine.startsWith("- id:") ? [] : (/\[([^\]]*)\]/u.exec(idsLine)?.[1] ?? "").split(",").map((s) => s.trim()).filter((s) => s !== "");
  if (ids.length === 0) throw new Error(`monster_templates.yaml 里 ${monsterId} 没有 skill_ids`);
  const skills = read("skill/skills.yaml").split("\n");
  return new Map(
    ids.map((id) => {
      const from = skills.findIndex((l) => l.trim() === `- id: ${id}`);
      const rest = from < 0 ? [] : skills.slice(from + 1);
      const end = rest.findIndex((l) => l.startsWith("- id:"));
      const line = (end < 0 ? rest : rest.slice(0, end)).find((l) => l.trim().startsWith("anim:"));
      return [id, line === undefined ? "" : (/anim:\s*([a-z0-9_]+)/u.exec(line)?.[1] ?? "")];
    }),
  );
}
