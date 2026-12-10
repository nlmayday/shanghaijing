// 传送目的地视图与传送命令（P2-C10，S07 asset_views.proto；24 §6）：向服务端要目的地视图、按信封请求 ID 收回复，
// 只存服务端的值。费用、风险、禁止原因都不在客户端算；传送命令的期望价取视图里的费用。
import { create } from "@bufbuild/protobuf";
import { TeleportSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { TeleportDestinationsRequestSchema, type TeleportDestinationsView } from "../../gen/shj/v1/asset_views_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";
import type { AssetNet } from "./session";

export interface TeleportState {
  readonly view: TeleportDestinationsView | null;
  /** 最近一次取目的地视图失败（旧视图仍保留）。 */
  readonly failed: boolean;
}

export interface TeleportStore {
  get(): TeleportState;
  subscribe(listener: () => void): () => void;
  /** 打开传送时请求：传送 NPC 或界碑的实体 ID，必填（服务端对 0 回 1060），为 0 时不发、直接标为失败。 */
  request(npcEntityId: bigint): void;
  dispose(): void;
}

export function createTeleportStore(net: AssetNet): TeleportStore {
  let state: TeleportState = { view: null, failed: false };
  const pending = new Set<string>();
  const listeners = new Set<() => void>();
  const set = (next: Partial<TeleportState>): void => {
    state = { ...state, ...next };
    listeners.forEach((fn) => fn());
  };
  const offDown = net.subscribeDownlink(({ envelope, requestId }) => {
    if (!pending.has(requestId)) return;
    const payload = envelope.payload;
    if (payload.case === "teleportDestinationsView") {
      pending.delete(requestId);
      set({ view: payload.value, failed: false });
    } else if (payload.case === "error") {
      pending.delete(requestId);
      set({ failed: true });
    }
  });
  const offIssue = net.subscribeIssues((issue) => {
    if (pending.delete(issue.requestId)) set({ failed: true });
  });
  return {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    request(npcEntityId) {
      if (npcEntityId === 0n) {
        set({ failed: true });
        return;
      }
      pending.add(net.sendIntent({ case: "teleportDestinationsRequest", value: create(TeleportDestinationsRequestSchema, { npcEntityId }) }));
      set({ failed: false });
    },
    dispose() {
      offDown();
      offIssue();
      listeners.clear();
    },
  };
}

export interface TeleportIntent {
  readonly destinationId: string;
  /** 视图里的费用（TeleportDestination.cost），即期望价。 */
  readonly cost: bigint;
  readonly currencyId: string;
  readonly npcEntityId: bigint;
}

export function teleportSpec(i: TeleportIntent): AssetCommandSpec {
  const body = { case: "teleport", value: create(TeleportSchema, { destinationId: i.destinationId, expectedPrice: i.cost, currencyId: i.currencyId, npcEntityId: i.npcEntityId }) } as const;
  return assetCommandSpec(`teleport:${i.destinationId}`, AssetOperation.TELEPORT, [], body);
}
