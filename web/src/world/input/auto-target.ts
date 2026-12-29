// 被打时自动选中（总指挥 2026-12-26 手感裁定①）：自己没有目标时被怪打，选中打自己的那只。
// 只选怪：被玩家打不自动选（自由 PK 下自动把玩家设为目标容易误伤，等设计口径）。
import { EntityKind } from "../../gen/shj/v1/common_types_pb";

export interface HitContext {
  readonly selfId: bigint;
  readonly selected: bigint | null;
  readonly sourceId: bigint;
  readonly targetId: bigint;
  readonly kindOf: (id: bigint) => EntityKind | undefined;
}

export function attackerToSelect(c: HitContext): bigint | null {
  // 来源为 0：出手者在视野外（ISS-366），不选、不查。
  if (c.selected !== null || c.targetId !== c.selfId || c.sourceId === 0n) return null;
  return c.kindOf(c.sourceId) === EntityKind.MONSTER ? c.sourceId : null;
}
