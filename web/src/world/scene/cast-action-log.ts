// 出招时精灵实际播的动作（开发构建）：想播什么（专用动作或基础动作）、实际播了什么（图集缺动作时的回退结果）。
// 验收换图集用（总指挥 2026-12-31：m208 三招分别播 attack_miasma、attack_pounce、attack_tide，普攻播 attack）。
// 每帧都会调用，同一精灵连着播同一动作只记一条；正式构建不记。
export interface CastActionEntry {
  readonly resourceId: string;
  readonly wanted: string;
  readonly shown: string;
  readonly atMs: number;
}

export interface CastActionLog {
  record(resourceId: string, wanted: string, shown: string, atMs: number): void;
  entries(): readonly CastActionEntry[];
}

export function createCastActionLog(enabled: boolean, size: number): CastActionLog {
  let list: readonly CastActionEntry[] = [];
  const last = new Map<string, string>();
  return {
    record(resourceId, wanted, shown, atMs) {
      if (!enabled) return;
      const key = `${wanted}|${shown}`;
      if (last.get(resourceId) === key) return;
      last.set(resourceId, key);
      list = [...list, { resourceId, wanted, shown, atMs }].slice(-size);
    },
    entries: () => list,
  };
}

/** 世界里所有角色共用的一份（调试探针 castActions() 读它）。 */
export const castActionLog = createCastActionLog(__SHJ_DEV_PAGES__, 40);
