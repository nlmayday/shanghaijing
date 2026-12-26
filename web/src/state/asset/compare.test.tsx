// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { t } from "../../i18n";
import { CompareVerdict, ItemCompareEntrySchema, ItemCompareReplySchema } from "../../gen/shj/v1/asset_views_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import { ConnectedComparePanel } from "../../app/panels/compare/ConnectedComparePanel";
import { compareRecommendationOf, compareRowsOf, createItemCompare } from "./compare";
import { createFakeAssetNet } from "./testing/fake-net";

afterEach(cleanup);

const label = (id: string): string => `属性:${id}`;
const entry = (verdict: CompareVerdict, deltas: { statId: string; value: bigint }[] = []) =>
  create(ItemCompareEntrySchema, { equipSlot: "weapon", equippedInstanceId: "eq-2", verdict, deltas });
const reply = (over: MessageInitShape<typeof ItemCompareReplySchema> = {}) =>
  create(ItemCompareReplySchema, { itemId: "eq-1", equippable: true, panelVersion: 5n, entries: [entry(CompareVerdict.BETTER, [{ statId: "ATTACK", value: 12n }])], ...over });

describe("对比结论映射（结论由服务端判，客户端只换成面板的推荐档）", () => {
  it.each([
    [CompareVerdict.BETTER, "clear"],
    [CompareVerdict.EMPTY_SLOT, "clear"],
    [CompareVerdict.MIXED, "situational"],
    [CompareVerdict.WORSE, "none"],
    [CompareVerdict.EQUAL, "equal"],
    [CompareVerdict.UNSPECIFIED, "unknown"],
  ] as const)("%s -> %s", (verdict, expected) => {
    expect(compareRecommendationOf(verdict)).toBe(expected);
  });
});

describe("差值行（整数原值，不在客户端算）", () => {
  it("取服务端 deltas，带属性 ID（e2e 按 ID 对照穿戴后的属性变化）；比例类属性按 _bps 后缀标 bps，其余按点数", () => {
    const rows = compareRowsOf(entry(CompareVerdict.MIXED, [{ statId: "ATTACK", value: 12n }, { statId: "CRIT_RATE_bps", value: -150n }]), label);
    expect(rows).toEqual([
      { statId: "ATTACK", label: "属性:ATTACK", delta: 12, unit: "flat" },
      { statId: "CRIT_RATE_bps", label: "属性:CRIT_RATE_bps", delta: -150, unit: "bps" },
    ]);
  });
});

describe("物品对比请求与回复", () => {
  it("请求发 itemCompareRequest，按信封请求 ID 收回复；旧面板版本的回复丢弃", () => {
    const net = createFakeAssetNet();
    const store = createItemCompare(net);
    store.request("eq-1");
    const sent = net.sentOf("itemCompareRequest");
    expect(sent).toHaveLength(1);
    expect(store.get("eq-1")).toEqual({ phase: "loading" });
    net.deliver({ case: "itemCompareReply", value: reply() }, sent[0]?.requestId);
    expect(store.get("eq-1")).toMatchObject({ phase: "ready" });
    store.request("eq-1");
    const second = net.sentOf("itemCompareRequest")[1]?.requestId;
    net.deliver({ case: "itemCompareReply", value: reply({ panelVersion: 4n, entries: [] }) }, second);
    const cur = store.get("eq-1");
    expect(cur.phase === "ready" && cur.reply.panelVersion).toBe(5n);
  });

  it("失败回 ErrorReply 时显示错误态", () => {
    const net = createFakeAssetNet();
    const store = createItemCompare(net);
    store.request("eq-1");
    net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.UNAVAILABLE }) }, net.sentOf("itemCompareRequest")[0]?.requestId);
    expect(store.get("eq-1").phase).toBe("error");
  });
});

function show(r: ReturnType<typeof reply> | null) {
  const net = createFakeAssetNet();
  const store = createItemCompare(net);
  store.request("eq-1");
  if (r !== null) net.deliver({ case: "itemCompareReply", value: r }, net.sentOf("itemCompareRequest")[0]?.requestId);
  render(<ConnectedComparePanel store={store} itemId="eq-1" equipSlot="weapon" statLabel={label} />);
  return { net, store };
}

describe("ConnectedComparePanel", () => {
  it("回复前加载中", () => {
    show(null);
    expect(document.querySelector(".ui-compare")?.getAttribute("data-state")).toBe("loading");
  });
  it("BETTER：显示差值与“明确提升”", () => {
    show(reply());
    expect(screen.getByText("+12")).toBeTruthy();
    expect(screen.getByText("明确提升")).toBeTruthy();
  });
  it("EMPTY_SLOT：明确提升", () => {
    show(reply({ entries: [entry(CompareVerdict.EMPTY_SLOT, [{ statId: "ATTACK", value: 30n }])] }));
    expect(screen.getByText("明确提升")).toBeTruthy();
  });
  it("MIXED：情景提升", () => {
    show(reply({ entries: [entry(CompareVerdict.MIXED, [{ statId: "ATTACK", value: 5n }, { statId: "DEFENSE", value: -5n }])] }));
    expect(screen.getByText("情景提升")).toBeTruthy();
  });
  // 总指挥裁决（2026-12-02）：EQUAL 显示“两件属性相同”，不要求服务端补零值差值（deltas 通常为空）。
  it("EQUAL：不显示推荐，写“两件属性相同”；服务端不带差值行时也一样", () => {
    show(reply({ entries: [entry(CompareVerdict.EQUAL, [])] }));
    expect(document.querySelector(".ui-compare__rec")).toBeNull();
    expect(screen.getByText(t("loc.ui.compare.equal"))).toBeTruthy();
  });
  it("WORSE：不显示推荐，差值行显示下降符号", () => {
    show(reply({ entries: [entry(CompareVerdict.WORSE, [{ statId: "ATTACK", value: -8n }])] }));
    expect(document.querySelector(".ui-compare__rec")).toBeNull();
    expect(screen.getByText("−8")).toBeTruthy();
  });
  it("不能穿：显示禁用原因，不显示差值", () => {
    show(reply({ equippable: false, entries: [], blockErrorCode: ErrorCode.EQUIP_REQUIREMENT_UNMET }));
    expect(document.querySelector(".ui-compare")?.getAttribute("data-state")).toBe("disabled");
  });
  it("该物品没有对应穿戴位的条目：空态", () => {
    show(reply({ entries: [] }));
    expect(document.querySelector(".ui-compare")?.getAttribute("data-state")).toBe("empty");
  });
  it("新回复到达后刷新", () => {
    const { net, store } = show(reply());
    store.request("eq-1");
    act(() => net.deliver({ case: "itemCompareReply", value: reply({ panelVersion: 6n, entries: [entry(CompareVerdict.WORSE, [{ statId: "ATTACK", value: -3n }])] }) }, net.sentOf("itemCompareRequest")[1]?.requestId));
    expect(screen.getByText("−3")).toBeTruthy();
  });
});
