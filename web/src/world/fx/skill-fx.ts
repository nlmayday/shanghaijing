// 技能 ID 到表现键的客户端副本（数据在 skill-fx.json，与技能配置同源，服务端测试核对）。
import table from "./skill-fx.json";

export interface SkillFxKeys {
  readonly cast: string;
  readonly impact: string;
  /** 持续区域等的专属表现键；没有为空串。 */
  readonly vfx: string;
  /** 持续区域的显示时长（毫秒），与效果配置的 duration_ms 一致；没有区域时缺省。 */
  readonly zoneMs?: number;
}

const skills: Readonly<Record<string, SkillFxKeys>> = table.skills;

export function fxKeysOf(skillId: string): SkillFxKeys | undefined {
  return Object.hasOwn(skills, skillId) ? skills[skillId] : undefined;
}

/** 表里出现的全部表现键（去重、非空）。 */
export function registeredFxKeys(): string[] {
  const keys = new Set<string>();
  for (const k of Object.values(skills)) for (const key of [k.cast, k.impact, k.vfx]) if (key !== "") keys.add(key);
  return [...keys];
}
