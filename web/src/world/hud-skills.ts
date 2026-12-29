// 世界侧给技能区取数（P1-C10）：把状态层的装配、冷却、资源与目标整理成技能区的展示数据。
// 冷却只做“服务端到期时刻 − 服务端时钟估计”的换算；距离、资源只给提示，最终判定在服务端。
import type { HudSkill, HudSkillBar, SkillSlot, SkillTipInfo } from "../app/panels/hud/skill-types";
import { EMPTY_SKILL_BAR, type SkillFailure } from "../app/panels/hud/skill-types";
import { hasCopy, lookupCopy } from "../i18n";
import type { SelfStatus, WorldState } from "../state/world";
import { skillDisplayOf, type SkillDisplay } from "./skill-display";
import type { SkillStage } from "./input/skill-input";
import { skillFacts, type FactsCandidate, type SkillFacts } from "./skill-facts";
import { stanceFromProto } from "./skill-target";

/** 技能输入层的界面状态（world/input/skill-input.ts 维护）。 */
export interface SkillUi {
  readonly pendingSkillId: string | null;
  readonly failure: SkillFailure | null;
}

export interface SkillBarInput {
  readonly selected: bigint | null;
  /** 自己的位置，米。 */
  readonly self: { readonly x: number; readonly y: number };
  /** 服务端 Unix 毫秒的估计；未知为 null（冷却按已就绪算）。 */
  readonly serverUnixMs: number | null;
  readonly ui: SkillUi;
}

const MS_PER_M = 1000;
/** 冷却剩余按这个粒度向上取整，避免 HUD 每帧都因数值变化而重渲染。 */
const COOLDOWN_STEP_MS = 100;
const CLASS_SLOTS: readonly SkillSlot[] = ["s1", "s2", "s3"];

function cooldownLeft(self: SelfStatus, skillId: string, serverUnixMs: number | null): { left: number; total: number } {
  const cd = self.cooldowns.get(skillId);
  if (cd === undefined || serverUnixMs === null) return { left: 0, total: cd?.totalMs ?? 0 };
  const raw = cd.readyAtUnixMs - serverUnixMs;
  return { left: raw <= 0 ? 0 : Math.ceil(raw / COOLDOWN_STEP_MS) * COOLDOWN_STEP_MS, total: cd.totalMs };
}

function resourceOf(self: SelfStatus, resourceId: string): number {
  return resourceId === "mp" ? self.mp : (self.resources.get(resourceId)?.value ?? 0);
}

type StageInput = Pick<SkillBarInput, "selected" | "self" | "serverUnixMs">;

function factsOf(state: WorldState, self: SelfStatus, d: SkillDisplay, input: StageInput): SkillFacts {
  return skillFacts(d, {
    selfId: self.entityId,
    selected: candidateOf(state, input),
    selfEffects: self.effects,
    recastExpiresAtUnixMs: self.recastWindows.get(d.skillId),
    serverUnixMs: input.serverUnixMs,
  });
}

const BLOCK_KEY = { need_ally: "loc.ui.hud.skill.need_ally", need_enemy: "loc.ui.hud.skill.need_enemy" } as const;

/**
 * 施放时用哪一段、带哪个目标（skill-input 的 stageFor，P2-C12），与键面同一份事实。
 * 旧服务端（没有目标规则）且二段窗口没开：null，照技能显示数据与选中目标提交（旧口径）。
 */
export function skillStageOf(state: WorldState, input: StageInput, skillId: string): SkillStage | null {
  const self = state.self;
  if (self === null) return null;
  const d = skillDisplayOf(self, skillId);
  const f = factsOf(state, self, d, input);
  if (d.targetRule === "unspecified" && f.recastLeftMs === 0) return null;
  return { aimKind: f.aimKind, rangeM: f.rangeM, targetId: f.targetId, ...(f.targetBlock !== undefined ? { blockText: lookupCopy(BLOCK_KEY[f.targetBlock]) } : {}) };
}

function skillOf(state: WorldState, self: SelfStatus, skillId: string, slot: SkillSlot, input: SkillBarInput): HudSkill {
  const d = skillDisplayOf(self, skillId);
  const cd = cooldownLeft(self, skillId, input.serverUnixMs);
  const f = factsOf(state, self, d, input);
  return {
    skillId,
    slot,
    name: lookupCopy(d.nameKey !== "" ? d.nameKey : `loc.skill.${skillId}.name`),
    aimKind: f.aimKind,
    shape: d.shape,
    rangeM: f.rangeM,
    unlocked: slot === "basic" || self.unlockedSkillIds.includes(skillId),
    cooldownLeftMs: cd.left,
    cooldownTotalMs: cd.total,
    baseCooldownMs: d.baseCooldownMs,
    resourceShort: d.cost > 0 && resourceOf(self, d.resourceId) < d.cost,
    noTarget: f.noTarget,
    ...(f.targetBlock !== undefined ? { targetBlock: f.targetBlock } : {}),
    outOfRange: f.outOfRange,
    offensive: f.offensive,
    ...(f.conditionReason !== null ? { conditionReason: f.conditionReason } : {}),
    ...(f.recastLeftMs > 0 ? { recastLeftMs: f.recastLeftMs, recastTotalMs: f.recastTotalMs } : {}),
    tip: f.conditionLines.length > 0 ? { ...tipOf(d), conditions: f.conditionLines } : tipOf(d),
  };
}

/** 选中的实体换成判目标用的候选（距离按米）；没选中或已不在视野为 null。 */
function candidateOf(state: WorldState, input: StageInput): FactsCandidate | null {
  const target = input.selected === null ? undefined : state.entities.get(input.selected);
  if (target === undefined) return null;
  const distM = Math.hypot(target.position.xMm / MS_PER_M - input.self.x, target.position.yMm / MS_PER_M - input.self.y);
  return { id: target.id, stance: stanceFromProto(target.stance), distM, effects: target.effects };
}

/** 文案键为空或文案表里还没有（其他门派的键先下发、中文后补）：当作没有，不显示键名。 */
const copyOrNull = (key: string): string | null => (key === "" || !hasCopy(key) ? null : lookupCopy(key));

/** 技能提示内容：只换文案、不算数值（预计伤害由服务端给）。 */
function tipOf(d: SkillDisplay): SkillTipInfo {
  return {
    known: d.known,
    description: copyOrNull(d.descriptionKey),
    damageType: d.damageType === "" ? null : d.damageType,
    cost: d.cost > 0 ? { resourceId: d.resourceId, amount: d.cost } : null,
    windupMs: d.known ? d.windupMs : null,
    effect: copyOrNull(d.effectSummaryKey),
    damage: d.damageMin === 0 && d.damageMax === 0 ? null : { min: d.damageMin, max: d.damageMax },
  };
}

/** 第 index 个门派主动键（0 起）对应的技能 ID：按槽位取，空槽（空串）与越界返回 undefined，后面的技能不往前挪（P2-A09）。 */
export function classSkillIdAt(self: Pick<SelfStatus, "equippedSkillIds">, index: number): string | undefined {
  const id = self.equippedSkillIds[index];
  return id === undefined || id === "" ? undefined : id;
}

export function readSkillBar(state: WorldState, input: SkillBarInput): HudSkillBar {
  const self = state.self;
  if (self === null) return EMPTY_SKILL_BAR;
  const ids: { id: string; slot: SkillSlot }[] = [];
  if (self.basicAttackSkillId !== "") ids.push({ id: self.basicAttackSkillId, slot: "basic" });
  CLASS_SLOTS.forEach((slot, i) => {
    const id = classSkillIdAt(self, i);
    if (id !== undefined) ids.push({ id, slot });
  });
  return {
    skills: ids.map(({ id, slot }) => skillOf(state, self, id, slot, input)),
    casting: self.casting !== null,
    pendingSkillId: input.ui.pendingSkillId,
    failure: input.ui.failure,
  };
}
