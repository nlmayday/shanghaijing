import type { WorldHandoff } from "./handoff";

export type FeedSource = { readonly kind: "net"; readonly handoff: WorldHandoff } | { readonly kind: "mock" } | { readonly kind: "none" };

/** 世界页用哪个数据源：选角交接的真实源优先；模拟源只在开发开关打开时可用，正式构建里不存在。 */
/** 地址显式要求模拟世界：#/world?mock=1（本地 e2e、开发页用）。 */
const MOCK_QUERY = /[?&]mock=1(?:&|$)/u;

/**
 * 世界页的数据源：有选角交接用真实连接；没有交接时，只有开发构建且地址显式带 mock=1 才进模拟世界，
 * 否则回选角。世界页整页刷新会丢交接，以前开发构建会掉进离线演示世界（2026-12-15 用户报“刷新后怪和 NPC 都不见了”）。
 */
export function resolveFeedSource(handoff: WorldHandoff | null, mockAllowed: boolean, hash: string): FeedSource {
  if (handoff !== null) return { kind: "net", handoff };
  return mockAllowed && MOCK_QUERY.test(hash) ? { kind: "mock" } : { kind: "none" };
}
