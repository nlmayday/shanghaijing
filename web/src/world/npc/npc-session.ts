// NPC 交互接到世界会话（P2-C14）：打开请求走数据源的意图出口，回复从下行收，走路用世界装配的寻路（与点地移动同一条路）。
// 点到的实体是 NPC 时走这里，不走选怪；其余点击、手动移动取消在途的打开。
import { create } from "@bufbuild/protobuf";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import { NpcServiceOpenSchema } from "../../gen/shj/v1/world_npc_pb";
import type { PositionMm } from "../../state/world/types";
import type { WorldFeed } from "../feed";
import { createNpcInteraction, type NpcInteraction, type NpcPhase } from "./npc-interaction";

export interface NpcSession {
  readonly interaction: NpcInteraction;
  /** 点到的实体是不是服务 NPC。 */
  isNpc(id: bigint): boolean;
  dispose(): void;
}

export interface NpcSessionDeps {
  readonly feed: Pick<WorldFeed, "store" | "sendIntent" | "subscribeDownlink">;
  readonly walkTo: (target: PositionMm) => boolean;
  readonly onChange: (phase: NpcPhase) => void;
  readonly now: () => number;
  readonly openTimeoutMs: number;
  /** 自己此刻的位置（预测后的）；给了就停在 NPC 跟前。 */
  readonly selfPosition?: () => PositionMm | null;
  /** 停在离 NPC 多远（毫米）。 */
  readonly stopShortMm?: number;
  /** 走到 NPC 跟前后等多久再发打开请求（毫秒）。 */
  readonly settleMs?: number;
  /** 知道服务距离时停在离它多近、判走到的容差（毫米）。 */
  readonly rangeMarginMm?: number;
  readonly arriveSlackMm?: number;
}

export function createNpcSession({ feed, walkTo, onChange, now, openTimeoutMs, selfPosition, stopShortMm, settleMs, rangeMarginMm, arriveSlackMm }: NpcSessionDeps): NpcSession {
  const npcAt = (id: bigint): PositionMm | null => {
    const e = feed.store.get().entities.get(id);
    return e !== undefined && e.kind === EntityKind.NPC ? e.position : null;
  };
  const interaction = createNpcInteraction({
    send: (npcEntityId) => feed.sendIntent({ case: "npcServiceOpen", value: create(NpcServiceOpenSchema, { npcEntityId }) }),
    walkTo,
    positionOf: npcAt,
    selfAlive: () => (feed.store.get().self?.lifeState ?? LifeState.ALIVE) === LifeState.ALIVE,
    onChange,
    now,
    openTimeoutMs,
    ...(selfPosition !== undefined && stopShortMm !== undefined ? { selfPosition, stopShortMm } : {}),
    ...(settleMs !== undefined ? { settleMs } : {}),
    ...(rangeMarginMm !== undefined ? { rangeMarginMm } : {}),
    ...(arriveSlackMm !== undefined ? { arriveSlackMm } : {}),
  });
  const off = feed.subscribeDownlink((m) => interaction.receive(m));
  return { interaction, isNpc: (id) => npcAt(id) !== null, dispose: off };
}
