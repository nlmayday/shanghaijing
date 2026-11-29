import type { CopyKey } from "../../i18n";
import type { AccountStore } from "../../state/account";
import type { EnterOutcome } from "../panels/roster/RosterPanel";

/**
 * 世界侧装配模块的形状。只用类型引用，不把世界侧代码（protobuf 运行时、网络层）带进首屏：
 * 真正的模块在点“进入”时才动态加载（world/enter-session.ts）。
 */
export interface EnterSessionModule {
  readonly enterFromRoster: (options: {
    readonly store: AccountStore;
    readonly characterId: string;
    readonly baseUrl: string;
    readonly origin: string;
    readonly clientBuild: string;
    readonly now: () => number;
  }) => Promise<{ readonly ok: true } | { readonly ok: false; readonly copyKey: CopyKey; readonly code: number | null }>;
}

export interface EnterWorldFlowOptions {
  readonly store: AccountStore;
  readonly characterId: string;
  readonly baseUrl: string;
  readonly clientBuild: string;
  readonly now: () => number;
  readonly load?: () => Promise<EnterSessionModule>;
}

const loadEnterSession = (): Promise<EnterSessionModule> => import("../../world/enter-session");

const UNAVAILABLE: EnterOutcome = { ok: false, copyKey: "loc.err.unavailable" };

/** 选角“进入”的后半段：懒加载世界侧 → 握手、进入世界、首个快照 → 成功才切世界页。任何失败都返回给选角页提示。 */
export async function enterWorldFlow(options: EnterWorldFlowOptions): Promise<EnterOutcome> {
  try {
    const mod = await (options.load ?? loadEnterSession)();
    const result = await mod.enterFromRoster({
      store: options.store,
      characterId: options.characterId,
      baseUrl: options.baseUrl,
      origin: window.location.origin,
      clientBuild: options.clientBuild,
      now: options.now,
    });
    if (!result.ok) return { ok: false, copyKey: result.copyKey };
    window.location.hash = "#/world";
    return { ok: true };
  } catch (err: unknown) {
    console.error("[enter-world] failed", err);
    return UNAVAILABLE;
  }
}
