// 控制状态的状态 ID 与种类（P2-A02 接线）：照 data/config/skill/status.yaml 的 category——HARD_CC 为硬控，
// BEHAVIOR_LIMIT 为沉默与缴械，ROOT 为定身，KNOCKBACK 为击退。world/control-state.ts 与状态图标行共用。
import type { HudControlKind } from "./hud-types";

export const CONTROL_KIND_BY_STATUS: ReadonlyMap<string, HudControlKind> = new Map([
  ["stun", "hard"],
  ["knockup", "hard"],
  ["fear", "hard"],
  ["daze", "hard"],
  ["silence", "silence"],
  ["disarm", "disarm"],
  ["root", "root"],
  ["knockback", "knockback"],
]);

export const CONTROL_STATUS_IDS: ReadonlySet<string> = new Set(CONTROL_KIND_BY_STATUS.keys());
