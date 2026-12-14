// 拾取列表的世界接线（P2-C13，UI-HUD-004）：按与自己的距离挑附近掉落给 HUD，单取、全取交拾取控制（108），
// 自动拾取按设置挑附近能拾取的掉落发意图。距离、归属、能否拾取最终都由服务端判定（ISS-215）：
// 这里的半径只决定列表里列哪些、自动拾取试哪些，不是拾取规则。
import { autoPickTargets, type AutoPickRules, type LootNotice } from "../app/panels/loot/loot-model";
import type { LootListView } from "../app/panels/loot/LootList";
import type { LootPickup } from "./loot-pickup";
import type { GroundLoot } from "./scene/loot-labels";

export interface LootHudDeps {
  /** 当前地图的地面掉落（世界坐标米）。 */
  readonly read: () => readonly GroundLoot[];
  /** 自己此刻的位置（米）；还没有时为 null。 */
  readonly self: () => { readonly x: number; readonly y: number } | null;
  /** 与掉落到期时刻同一时基的“现在”（服务端时钟估计）。 */
  readonly now: () => number;
  /** 列表半径（米，表现参数）。 */
  /** 列表半径（米），每次取：服务端拾取距离随快照下发后会变。 */
  readonly nearbyM: () => number;
  /** 自动拾取限流（表现参数，毫秒）：被拒后首次退避、连续被拒翻倍的上限、在途多久没结果算失败。 */
  readonly auto: { readonly backoffMs: number; readonly backoffMaxMs: number; readonly timeoutMs: number };
  readonly bagFull: () => boolean;
  readonly autoRules: () => AutoPickRules;
  readonly pickup: Pick<LootPickup, "pick" | "pending" | "notices">;
}

export interface LootHud {
  view(): LootListView;
  onPick(dropId: string, requestId: string): void;
  onPickAll(dropIds: readonly string[], requestId: string): void;
  /** 自动拾取：同一时间只有一单在途；没有在途、不在退避期时按此刻的附近掉落与设置发一条意图。 */
  autoTick(): void;
  /** 拾取控制报来的结果（只认自动拾取自己发的那一单）。 */
  settled(requestId: string, ok: boolean): void;
  /** 这件掉落此刻是否在列表半径内（点地上掉落时决定是拾取还是走过去）。 */
  isNear(dropId: string): boolean;
}

type ReadyView = Extract<LootListView, { phase: "ready" }>;

/** 背包满：背包容器占用格数到容量（拾取按钮禁用并说明；仍以服务端 BAG_FULL 为准）。视图还没到不算满。 */
export function bagFullOf(bag: { readonly capacity: number; readonly slots: readonly unknown[] } | null): boolean {
  return bag !== null && bag.capacity > 0 && bag.slots.length >= bag.capacity;
}

/** 与 at 的距离不超过 radiusM 的掉落，保持原顺序。 */
/** 列表半径：服务端下发了拾取距离（毫米）就用它，没下发（0）才用配置兜底（总指挥 2026-12-10）。 */
export function pickupRadiusM(serverMm: number, fallbackM: number): number {
  return serverMm > 0 ? serverMm / 1000 : fallbackM;
}

export function nearbyLoot(drops: readonly GroundLoot[], at: { readonly x: number; readonly y: number }, radiusM: number): readonly GroundLoot[] {
  const r2 = radiusM * radiusM;
  return drops.filter((d) => (d.xM - at.x) ** 2 + (d.yM - at.y) ** 2 <= r2);
}

const sameItems = <T>(a: readonly T[], b: readonly T[]): boolean => a.length === b.length && a.every((x, i) => x === b[i]);

function sameView(a: ReadyView, b: ReadyView): boolean {
  return a.bagFull === b.bagFull && sameItems(a.drops, b.drops) && sameItems(a.pending, b.pending) && sameItems(a.notices, b.notices);
}

export function createLootHud(deps: LootHudDeps): LootHud {
  let last: ReadyView | null = null;
  /** 自动拾取已试过的掉落：被拒后留在地上不重复发；离开半径（或消失）后清掉，回来再试。 */
  let tried: ReadonlySet<string> = new Set();
  let inFlight: { readonly requestId: string; readonly sentAt: number } | null = null;
  let backoff = 0;
  let nextAt = Number.NEGATIVE_INFINITY;

  const finish = (ok: boolean): void => {
    inFlight = null;
    backoff = ok ? 0 : Math.min(deps.auto.backoffMaxMs, backoff === 0 ? deps.auto.backoffMs : backoff * 2);
    nextAt = deps.now() + backoff;
  };

  const near = (): readonly GroundLoot[] => {
    const at = deps.self();
    return at === null ? [] : nearbyLoot(deps.read(), at, deps.nearbyM());
  };

  return {
    view() {
      const notices: readonly LootNotice[] = deps.pickup.notices();
      const next: ReadyView = { phase: "ready", drops: near(), bagFull: deps.bagFull(), pending: [...deps.pickup.pending()], notices };
      if (last === null || !sameView(last, next)) last = next;
      return last;
    },
    onPick: (dropId, requestId) => deps.pickup.pick([dropId], requestId),
    onPickAll: (dropIds, requestId) => deps.pickup.pick(dropIds, requestId),
    autoTick() {
      const nowMs = deps.now();
      if (inFlight !== null && nowMs - inFlight.sentAt >= deps.auto.timeoutMs) finish(false);
      if (inFlight !== null || nowMs < nextAt) return;
      const drops = near();
      const ids = new Set(drops.map((d) => d.dropId));
      tried = new Set([...tried].filter((id) => ids.has(id)));
      const ctx = { nowMs, bagFull: deps.bagFull() };
      const targets = autoPickTargets(drops, deps.autoRules(), ctx, deps.pickup.pending()).filter((id) => !tried.has(id));
      if (targets.length === 0) return;
      tried = new Set([...tried, ...targets]);
      const requestId = deps.pickup.pick(targets);
      if (requestId !== null) inFlight = { requestId, sentAt: nowMs };
    },
    settled(requestId, ok) {
      if (inFlight?.requestId === requestId) finish(ok);
    },
    isNear: (dropId) => near().some((d) => d.dropId === dropId),
  };
}
