// 属性明细（UI-CHAR-002）：角色窗口打开时订阅 AttributeDetailView，关闭时退订（world_combat.proto AttributeDetailRequest）。
// 只存服务端下发的完整视图；上限、溢出、来源都由服务端给，客户端不汇总、不判断上限（02_requirements/05 §10.5）。
import { create } from "@bufbuild/protobuf";
import { AttributeDetailRequestSchema, type AttributeDetailView } from "../../gen/shj/v1/world_combat_pb";
import type { AssetNet } from "./session";

export interface AttrDetailState {
  readonly view: AttributeDetailView | null;
  /** 最近一次订阅请求失败（旧视图仍保留）。 */
  readonly failed: boolean;
}

export interface AttrDetailStore {
  get(): AttrDetailState;
  subscribe(listener: () => void): () => void;
  /** 角色窗口打开：订阅（服务端先回一条，之后每次属性重算推一条）。重复订阅幂等。 */
  open(): void;
  /** 角色窗口关闭：退订。 */
  close(): void;
  dispose(): void;
}

export function createAttrDetailStore(net: AssetNet): AttrDetailStore {
  let state: AttrDetailState = { view: null, failed: false };
  const pending = new Set<string>();
  const listeners = new Set<() => void>();
  const set = (next: Partial<AttrDetailState>): void => {
    state = { ...state, ...next };
    listeners.forEach((fn) => fn());
  };
  const offDown = net.subscribeDownlink(({ envelope, requestId }) => {
    const payload = envelope.payload;
    if (payload.case === "attributeDetailView") {
      pending.delete(requestId);
      const current = state.view?.panelVersion ?? -1n;
      if (payload.value.panelVersion >= current) set({ view: payload.value, failed: false });
    } else if (payload.case === "error" && pending.delete(requestId)) {
      set({ failed: true });
    }
  });
  const offIssue = net.subscribeIssues((issue) => {
    if (pending.delete(issue.requestId)) set({ failed: true });
  });
  // 断线时服务端清掉订阅；窗口还开着就在重新上线后补发一次（后端 2026-12-25）。
  let opened = false;
  let online = net.getState().status === "online";
  const offState = net.subscribeState((s) => {
    const now = s.status === "online";
    if (now && !online && opened) pending.add(send(true));
    online = now;
  });
  const send = (subscribe: boolean): string => net.sendIntent({ case: "attributeDetailRequest", value: create(AttributeDetailRequestSchema, { subscribe }) });
  return {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    open() {
      opened = true;
      pending.add(send(true));
      if (state.failed) set({ failed: false });
    },
    close() {
      opened = false;
      send(false);
    },
    dispose() {
      offDown();
      offIssue();
      offState();
      listeners.clear();
    },
  };
}
