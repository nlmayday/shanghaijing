// 物品对比（S07 asset_views.proto）：请求服务端算好的逐项差值与结论；客户端只做显示映射，不判断好坏、不算差值。
import { create } from "@bufbuild/protobuf";
import { CompareVerdict, ItemCompareRequestSchema, type ItemCompareEntry, type ItemCompareReply } from "../../gen/shj/v1/asset_views_pb";
import type { CompareRecommendationProp, CompareRow } from "../../ui";
import type { AssetNet } from "./session";

export type CompareState =
  | { readonly phase: "loading" }
  | { readonly phase: "error" }
  | { readonly phase: "ready"; readonly reply: ItemCompareReply };

export interface ItemCompare {
  get(itemId: string): CompareState;
  subscribe(listener: () => void): () => void;
  /** 选中装备、打开提示或比较面板时请求；每次请求都以最新回复为准（旧面板版本的回复丢弃）。 */
  request(itemId: string): void;
  dispose(): void;
}

/**
 * 服务端结论 → 对比面板推荐档（04_ux/02 §5.2 只有三档）。
 * BETTER、EMPTY_SLOT（该部位没装备，总指挥 2026-12-02）→ 明确提升；MIXED（有得有失）→ 情景提升；
 * EQUAL → 不显示推荐，写“两件属性相同”（总指挥 2026-12-02，不要求服务端补零值差值）；WORSE → 不显示推荐（三档里没有“下降”，由差值行的下降符号表达）；
 * 未指定 → 无法自动判断。
 */
export function compareRecommendationOf(verdict: CompareVerdict): CompareRecommendationProp {
  switch (verdict) {
    case CompareVerdict.BETTER:
    case CompareVerdict.EMPTY_SLOT:
      return "clear";
    case CompareVerdict.MIXED:
      return "situational";
    case CompareVerdict.WORSE:
      return "none";
    case CompareVerdict.EQUAL:
      return "equal";
    default:
      return "unknown";
  }
}

const BPS_SUFFIX = /_bps$/iu;

/** 逐项差值原样取服务端 deltas（新值减旧值，同 StatEntry 单位）；比例类属性（_bps 后缀）按万分点显示。 */
export function compareRowsOf(entry: ItemCompareEntry, labelOf: (statId: string) => string): CompareRow[] {
  return entry.deltas.map((d) => ({ statId: d.statId, label: labelOf(d.statId), delta: Number(d.value), unit: BPS_SUFFIX.test(d.statId) ? "bps" : "flat" }));
}

const LOADING: CompareState = { phase: "loading" };

export function createItemCompare(net: AssetNet): ItemCompare {
  const states = new Map<string, CompareState>();
  const pending = new Map<string, string>();
  const listeners = new Set<() => void>();
  const set = (itemId: string, state: CompareState): void => {
    states.set(itemId, state);
    listeners.forEach((fn) => fn());
  };
  const offDown = net.subscribeDownlink(({ envelope, requestId }) => {
    const itemId = pending.get(requestId);
    if (itemId === undefined) return;
    const payload = envelope.payload;
    if (payload.case === "itemCompareReply") {
      pending.delete(requestId);
      const cur = states.get(itemId);
      if (cur?.phase === "ready" && payload.value.panelVersion < cur.reply.panelVersion) return;
      set(itemId, { phase: "ready", reply: payload.value });
    } else if (payload.case === "error") {
      pending.delete(requestId);
      set(itemId, { phase: "error" });
    }
  });
  const offIssue = net.subscribeIssues((issue) => {
    const itemId = pending.get(issue.requestId);
    if (itemId === undefined) return;
    pending.delete(issue.requestId);
    set(itemId, { phase: "error" });
  });
  return {
    get: (itemId) => states.get(itemId) ?? LOADING,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    request(itemId) {
      const id = net.sendIntent({ case: "itemCompareRequest", value: create(ItemCompareRequestSchema, { itemId }) });
      pending.set(id, itemId);
    },
    dispose() {
      offDown();
      offIssue();
      listeners.clear();
    },
  };
}
