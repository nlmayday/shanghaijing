// 状态层容器骨架（05_technology/01 §7；AGENTS.md §6）：只保存服务端权威快照，
// 以及明确标注为 local-prediction 的本地预测。客户端不在这里计算伤害、掉落和价格。

export interface ServerSnapshot<T> {
  readonly value: T;
  /** 服务端给的单调修订号（tick 或版本），旧的不覆盖新的。 */
  readonly revision: number;
}

export interface Prediction<P> {
  readonly value: P;
  readonly source: "local-prediction";
  /** 预测基于哪一个服务端修订；更新的快照到达即作废。 */
  readonly basedOnRevision: number;
  readonly createdAtMs: number;
}

export interface StoreState<T, P> {
  readonly server: ServerSnapshot<T> | null;
  readonly predictions: ReadonlyMap<string, Prediction<P>>;
}

export interface AuthoritativeStore<T, P> {
  get(): StoreState<T, P>;
  /** 接收服务端快照；修订号不大于当前时忽略并返回 false。 */
  applyServer(value: T, revision: number): boolean;
  predict(key: string, value: P, nowMs: number): void;
  dropPrediction(key: string): void;
  subscribe(listener: () => void): () => void;
}

export function createAuthoritativeStore<T, P>(): AuthoritativeStore<T, P> {
  let state: StoreState<T, P> = Object.freeze({ server: null, predictions: new Map() });
  const listeners = new Set<() => void>();

  const commit = (next: StoreState<T, P>): void => {
    state = Object.freeze(next);
    listeners.forEach((fn) => fn());
  };

  return {
    get: () => state,
    applyServer(value, revision) {
      if (state.server && revision <= state.server.revision) return false;
      const kept = [...state.predictions].filter(([, p]) => p.basedOnRevision >= revision);
      commit({ server: Object.freeze({ value, revision }), predictions: new Map(kept) });
      return true;
    },
    predict(key, value, nowMs) {
      const prediction: Prediction<P> = Object.freeze({
        value,
        source: "local-prediction",
        basedOnRevision: state.server?.revision ?? 0,
        createdAtMs: nowMs,
      });
      commit({ server: state.server, predictions: new Map(state.predictions).set(key, prediction) });
    },
    dropPrediction(key) {
      if (!state.predictions.has(key)) return;
      const next = new Map(state.predictions);
      next.delete(key);
      commit({ server: state.server, predictions: next });
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}
