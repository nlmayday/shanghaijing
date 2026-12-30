// 游戏页的拾取接线（P2-C13）：拾取控制（108 与逐件结果）、附近掉落给 HUD 拾取列表、自动拾取按 HUD 轮询间隔试一次、
// 点地上掉落。只在真实连接里建（模拟源没有资产会话与拾取结果）。
import { autoPickOf, type SettingValues } from "../app/panels/settings/settings-model";
import type { LootSource } from "../app/panels/loot/ConnectedLootList";
import lootConfig from "../app/panels/loot/loot-config.json";
import hudConfig from "../app/panels/hud/hud-config.json";
import { ContainerKind } from "../gen/shj/v1/asset_types_pb";
import type { DownlinkMessage, IntentIssue } from "../net";
import type { KnownPayload } from "../net/codec";
import type { AssetSession } from "../state/asset";
import { containerOf } from "../state/asset/view";
import { bagFullOf, createLootHud, pickupRadiusM } from "./loot-hud";
import { createLootPickup } from "./loot-pickup";
import type { GroundLoot } from "./scene/loot-labels";

export interface WorldLootDeps {
  readonly sendIntent: (payload: KnownPayload, requestId?: string) => string;
  readonly subscribeDownlink: (listener: (message: DownlinkMessage) => void) => () => void;
  /** 发送问题（断线后结果不明的拾取按 request_id 查询）。 */
  readonly subscribeIssues?: (listener: (issue: IntentIssue) => void) => () => void;
  readonly read: () => readonly GroundLoot[];
  /** 服务端下发的拾取距离（毫米，WorldSnapshot.pickup_range_mm）；没下发为 0。 */
  readonly pickupRangeMm: () => number;
  readonly self: () => { readonly x: number; readonly y: number } | null;
  readonly now: () => number;
  readonly assets: Pick<AssetSession, "get">;
  /** 账号设置（自动拾取规则）。 */
  readonly settings: () => SettingValues;
}

export interface WorldLoot {
  readonly source: LootSource;
  /** 点到地上的一件掉落：在列表半径内就发拾取并返回 true；远的返回 false（照常走过去）。 */
  click(dropId: string): boolean;
  dispose(): void;
}

export function createWorldLoot(deps: WorldLootDeps): WorldLoot {
  let onSettled: (requestId: string, ok: boolean) => void = () => undefined;
  const pickup = createLootPickup({
    send: deps.sendIntent,
    subscribeDownlink: deps.subscribeDownlink,
    ...(deps.subscribeIssues === undefined ? {} : { subscribeIssues: deps.subscribeIssues }),
    drops: deps.read,
    now: deps.now,
    noticeMs: lootConfig.noticeMs,
    toast: lootConfig.toast,
    onChange: () => undefined,
    onSettled: (requestId, ok) => onSettled(requestId, ok),
    pendingRetry: { ...lootConfig.pendingRetry, schedule: (fn, ms) => void setTimeout(fn, ms) },
  });
  const hud = createLootHud({
    read: deps.read,
    self: deps.self,
    now: deps.now,
    nearbyM: () => pickupRadiusM(deps.pickupRangeMm(), lootConfig.nearbyM),
    auto: lootConfig.auto,
    bagFull: () => bagFullOf(containerOf(deps.assets.get().assets, ContainerKind.BAG)),
    autoRules: () => autoPickOf(deps.settings()),
    pickup,
  });
  onSettled = (requestId, ok) => hud.settled(requestId, ok);
  const timer = setInterval(() => hud.autoTick(), hudConfig.pollMs);
  return {
    source: { read: () => hud.view(), gains: () => pickup.gains(), now: deps.now, onPick: (id, rq) => hud.onPick(id, rq), onPickAll: (ids, rq) => hud.onPickAll(ids, rq) },
    click(dropId) {
      if (!hud.isNear(dropId)) return false;
      pickup.pick([dropId]);
      return true;
    },
    dispose() {
      clearInterval(timer);
      pickup.dispose();
    },
  };
}
