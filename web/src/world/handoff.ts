// 选角到世界页的交接：进入世界成功后放下，世界页挂载时取走（只能取一次）。
// 交接内容是同一个 NetClient、已绑定下行的世界数据源和选中的角色，不含任何令牌。
import type { NetClient } from "../net";
import type { WorldFeed } from "./feed";

export interface WorldHandoff {
  readonly net: NetClient;
  readonly feed: WorldFeed;
  readonly characterId: string;
}

let pending: WorldHandoff | null = null;

export function setHandoff(handoff: WorldHandoff): void {
  pending = handoff;
}

export function takeHandoff(): WorldHandoff | null {
  const h = pending;
  pending = null;
  return h;
}

export function hasHandoff(): boolean {
  return pending !== null;
}
