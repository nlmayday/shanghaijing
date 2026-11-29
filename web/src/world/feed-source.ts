import type { WorldHandoff } from "./handoff";

export type FeedSource = { readonly kind: "net"; readonly handoff: WorldHandoff } | { readonly kind: "mock" } | { readonly kind: "none" };

/** 世界页用哪个数据源：选角交接的真实源优先；模拟源只在开发开关打开时可用，正式构建里不存在。 */
export function resolveFeedSource(handoff: WorldHandoff | null, mockAllowed: boolean): FeedSource {
  if (handoff !== null) return { kind: "net", handoff };
  return mockAllowed ? { kind: "mock" } : { kind: "none" };
}
