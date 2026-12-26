// P2-C04：背包装备提示里的对比取服务端对比回复（ItemCompareReply：服务端整体重算后相减），不在客户端按展示属性相减。
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { CompareVerdict, ItemCompareEntrySchema, ItemCompareReplySchema } from "../../../gen/shj/v1/asset_views_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import type { CompareState } from "../../../state/asset/compare";
import type { ItemTip } from "../../../ui";
import { sampleDetail } from "../../dev/gallery-item-samples";
import { withServerCompare } from "./bag-compare";

const label = (id: string): string => `属性:${id}`;
const entry = (verdict: CompareVerdict, deltas: { statId: string; value: bigint }[], equipSlot = "weapon") => create(ItemCompareEntrySchema, { equipSlot, verdict, deltas });
const ready = (over: MessageInitShape<typeof ItemCompareReplySchema> = {}): CompareState => ({
  phase: "ready",
  reply: create(ItemCompareReplySchema, { itemId: "eq-1", equippable: true, panelVersion: 3n, entries: [entry(CompareVerdict.EMPTY_SLOT, [{ statId: "ATTACK", value: 7n }, { statId: "CRIT_RATE_bps", value: 120n }])], ...over }),
});
const TIP: ItemTip = { kind: "equipment", detail: sampleDetail(), compare: [{ label: "客户端相减", delta: 99, unit: "flat" }] };

describe("背包装备提示的对比取服务端回复", () => {
  it("回复到了：差值与结论照服务端（空位也有对比），客户端相减的行不再显示", () => {
    const tip = withServerCompare(TIP, ready(), "weapon", label);
    expect(tip.kind === "equipment" ? tip.compare : "x").toBeUndefined();
    expect(tip.kind === "equipment" ? tip.compareView : null).toEqual({
      view: "ready",
      rows: [
        { statId: "ATTACK", label: "属性:ATTACK", delta: 7, unit: "flat" },
        { statId: "CRIT_RATE_bps", label: "属性:CRIT_RATE_bps", delta: 120, unit: "bps" },
      ],
      recommendation: "clear",
    });
  });

  it("多位部位按物品自己的部位取那一条", () => {
    const state = ready({ entries: [entry(CompareVerdict.WORSE, [{ statId: "ATTACK", value: -1n }], "ring_1"), entry(CompareVerdict.BETTER, [{ statId: "ATTACK", value: 2n }], "ring_2")] });
    const tip = withServerCompare(TIP, state, "ring_2", label);
    expect(tip.kind === "equipment" && tip.compareView?.view === "ready" ? tip.compareView.rows[0]?.delta : null).toBe(2);
  });

  it("不能穿：写服务端给的原因；还没回复：对比区显示加载中", () => {
    const blocked = withServerCompare(TIP, ready({ equippable: false, entries: [], blockErrorCode: ErrorCode.EQUIP_REQUIREMENT_UNMET }), "weapon", label);
    expect(blocked.kind === "equipment" ? blocked.compareView : null).toEqual({ view: "disabled", disabledReason: lookupCopy(errorCopyKey(ErrorCode.EQUIP_REQUIREMENT_UNMET)) });
    const loading = withServerCompare(TIP, { phase: "loading" }, "weapon", label);
    expect(loading.kind === "equipment" ? loading.compareView : null).toEqual({ view: "loading" });
  });

  it("堆叠物品的提示不动", () => {
    const stack: ItemTip = { kind: "stack", detail: { name: "灵草", quality: "ling", bound: false } };
    expect(withServerCompare(stack, ready(), "weapon", label)).toBe(stack);
  });
});
