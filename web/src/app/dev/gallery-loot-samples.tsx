import type { ReactNode } from "react";
import { tl } from "../../i18n/loot";
import { LootList, type LootListView } from "../panels/loot/LootList";
import type { LootDrop } from "../panels/loot/loot-model";
import type { SampleState } from "./gallery-samples";

// P2-C13 样张：拾取列表（UI-HUD-004）五种状态，以及整屏预览、技能表现试验页共用的示例掉落。
// 数据是写死的示例，不连服务端；到期时刻是相对“示例的现在”的绝对时刻。

const noop = (): void => undefined;

/** 拾取列表样张的“现在”。 */
export const SAMPLE_LOOT_NOW = 3_000_000;

const S = 1000;

/** 示例掉落：相对 nowMs 的绝对到期时刻；x、y 是相对自己的偏移（米），试验页用来摆位置。 */
export function sampleLootDrops(nowMs: number): readonly (LootDrop & { readonly dx: number; readonly dy: number })[] {
  const base = { count: 1, bound: false, highValue: false, riskSoul: false } as const;
  return [
    { ...base, dropId: "ring", name: tl("loc.ui.loot.sample.ring"), quality: "shen", category: "equipment", owner: "self", protectUntilMs: null, expiresAtMs: nowMs + 24 * S, highValue: true, dx: 2.2, dy: -1.6 },
    { ...base, dropId: "soul", name: tl("loc.ui.loot.sample.soul"), quality: "xian", category: "soul", owner: "other", protectUntilMs: nowMs + 18 * S, expiresAtMs: nowMs + 102 * S, riskSoul: true, dx: -1.8, dy: 1.4 },
    { ...base, dropId: "sword", name: tl("loc.ui.loot.sample.sword"), quality: "bao", category: "equipment", owner: "self", protectUntilMs: nowMs + 41 * S, expiresAtMs: nowMs + 115 * S, bound: true, dx: 1.4, dy: 1.8 },
    { ...base, dropId: "robe", name: tl("loc.ui.loot.sample.robe"), quality: "ling", category: "equipment", owner: "none", protectUntilMs: null, expiresAtMs: nowMs + 88 * S, dx: -2.4, dy: -1.2 },
    { ...base, dropId: "herb", name: tl("loc.ui.loot.sample.herb"), quality: "fan", category: "material", owner: "self", protectUntilMs: nowMs + 9 * S, expiresAtMs: nowMs + 47 * S, count: 3, dx: 0.4, dy: -2.6 },
    { ...base, dropId: "ore", name: tl("loc.ui.loot.sample.ore"), quality: "ling", category: "material", owner: "self", protectUntilMs: null, expiresAtMs: nowMs + 52 * S, count: 2, dx: 0.7, dy: -2.4 },
  ];
}

export function sampleLootView(nowMs: number, over: Partial<Extract<LootListView, { phase: "ready" }>> = {}): LootListView {
  return { phase: "ready", drops: sampleLootDrops(nowMs), bagFull: false, pending: [], notices: [], ...over };
}

/** 整屏预览 loot= 的几种情形。 */
export function sampleLootFor(mode: string, nowMs: number): LootListView | null {
  switch (mode) {
    case "near":
      return sampleLootView(nowMs, { pending: ["robe"] });
    case "full":
      return sampleLootView(nowMs, { bagFull: true });
    case "taken":
      return sampleLootView(nowMs, { drops: sampleLootDrops(nowMs).filter((d) => d.dropId !== "robe"), notices: [{ dropId: "robe", name: tl("loc.ui.loot.sample.robe"), kind: "taken" }] });
    default:
      return null;
  }
}

const list = (view: LootListView): ReactNode => (
  <div className="gallery-loot">
    <LootList view={view} now={() => SAMPLE_LOOT_NOW} onPick={noop} onPickAll={noop} />
  </div>
);

export function lootSample(state: SampleState): ReactNode {
  const view = (mode: string): LootListView => sampleLootFor(mode, SAMPLE_LOOT_NOW) ?? { phase: "loading" };
  switch (state) {
    case "loading":
      return list({ phase: "loading" });
    case "empty":
      return <small>{tl("loc.ui.loot.gallery_none")}</small>;
    case "error":
      return list({ phase: "error", errorText: tl("loc.ui.loot.sample.error") });
    case "disabled":
      // 背包满：单取、全取都禁用并说明。
      return list(view("full"));
    default:
      // 靠近时：一条在途；另一列是被别人先拾取后的提示。
      return (
        <span className="gallery-row">
          {list(view("near"))}
          {list(view("taken"))}
        </span>
      );
  }
}
