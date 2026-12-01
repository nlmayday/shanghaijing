// UI-HUD-004 拾取列表（P2-C13；04_ux/02 §4.2、§6.2；02_requirements/15 §6.4）：靠近掉落时出现在 HUD 右下的临时格里。
// 单取、全取只报意图（带 request_id，连点只发一条），结果以服务端为准；他人保护中、背包满时禁用并写明原因；
// 高价值归属物到期前强提示；被别人先拾取时条目消失、只提示“已被拾取”。倒计时按服务端给的绝对到期时刻与注入的现在。
import { useEffect, useState, type ReactElement, type ReactNode } from "react";
import { tl } from "../../../i18n/loot";
import { Button, type ButtonProps } from "../../../ui/Button";
import hudConfig from "../hud/hud-config.json";
import lootConfig from "./loot-config.json";
import { isUrgent, LOOT_SCREEN, pickAllTargets, visibleDrops, type LootDrop, type LootNotice } from "./loot-model";
import { LootRow } from "./LootRow";
import "./loot.css";

export type LootListView =
  | { readonly phase: "loading" }
  | { readonly phase: "error"; readonly errorText: string }
  | { readonly phase: "disabled"; readonly disabledReason: string }
  | {
      readonly phase: "ready";
      /** 拾取范围内的地面掉落（范围由服务端或世界层按服务端给的距离挑）。 */
      readonly drops: readonly LootDrop[];
      readonly bagFull: boolean;
      /** 已发出拾取意图、等服务端结果的条目。 */
      readonly pending: readonly string[];
      /** 服务端回来的拾取结果提示（被别人先拾取、失败原因），由调用方按结果生成与清除。 */
      readonly notices: readonly LootNotice[];
    };

export interface LootListProps {
  readonly view: LootListView;
  readonly now: () => number;
  readonly onPick: (dropId: string, requestId: string) => void;
  readonly onPickAll: (dropIds: readonly string[], requestId: string) => void;
}

/** 有条目时按 HUD 轮询间隔刷新倒计时。 */
function useNow(now: () => number, ticking: boolean): number {
  const [nowMs, setNowMs] = useState(now);
  useEffect(() => {
    setNowMs(now());
    if (!ticking) return undefined;
    const id = setInterval(() => setNowMs(now()), hudConfig.pollMs);
    return () => clearInterval(id);
  }, [now, ticking]);
  return nowMs;
}

function Shell({ phase, children }: { readonly phase: LootListView["phase"]; readonly children: ReactNode }): ReactElement {
  return (
    <section className="hud-loot" data-testid="loot-list" data-screen={LOOT_SCREEN} data-phase={phase} aria-label={tl("loc.ui.loot.title")}>
      {children}
    </section>
  );
}

function PickAll({ targets, bagFull, anyPending, onPickAll }: { readonly targets: readonly string[]; readonly bagFull: boolean; readonly anyPending: boolean; readonly onPickAll: LootListProps["onPickAll"] }): ReactElement {
  const common = { label: tl("loc.ui.loot.pick_all"), onPress: (requestId: string) => onPickAll(targets, requestId), hideNote: true } as const;
  let props: ButtonProps;
  if (bagFull) props = { ...common, state: "disabled", disabledReason: tl("loc.ui.loot.block.bag_full") };
  else if (targets.length === 0 && anyPending) props = { ...common, state: "pending" };
  else if (targets.length === 0) props = { ...common, state: "disabled", disabledReason: tl("loc.ui.loot.pick_all_none") };
  else props = { ...common, state: "idle" };
  return <Button {...props} />;
}

function Notices({ notices }: { readonly notices: readonly LootNotice[] }): ReactElement | null {
  if (notices.length === 0) return null;
  return (
    <ul className="hud-loot__notices" aria-live="polite">
      {notices.map((n) => (
        <li key={n.dropId} data-testid={`loot-notice-${n.dropId}`} data-kind={n.kind}>
          {n.kind === "taken" ? tl("loc.ui.loot.notice.taken", { name: n.name }) : tl("loc.ui.loot.notice.failed", { name: n.name, reason: tl(`loc.ui.loot.reason.${n.reason}`) })}
        </li>
      ))}
    </ul>
  );
}

function ReadyList({ view, nowMs, onPick, onPickAll }: { readonly view: Extract<LootListView, { phase: "ready" }>; readonly nowMs: number } & Pick<LootListProps, "onPick" | "onPickAll">): ReactElement | null {
  const drops = visibleDrops(view.drops, nowMs);
  if (drops.length === 0 && view.notices.length === 0) return null;
  const pending = new Set(view.pending);
  const urgent = drops.filter((d) => isUrgent(d, nowMs, lootConfig.urgentWarnMs));
  return (
    <Shell phase="ready">
      <header className="hud-loot__bar">
        <h2 className="hud-loot__title">{tl("loc.ui.loot.title")}</h2>
        <PickAll targets={pickAllTargets(drops, { nowMs, bagFull: view.bagFull }, pending)} bagFull={view.bagFull} anyPending={pending.size > 0} onPickAll={onPickAll} />
      </header>
      {urgent.length > 0 ? (
        <p className="hud-loot__urgent" role="alert">
          {tl("loc.ui.loot.urgent", { names: urgent.map((d) => d.name).join(tl("loc.ui.loot.name_sep")) })}
        </p>
      ) : null}
      {view.bagFull ? (
        <p className="hud-loot__full" data-testid="loot-bag-full">
          {tl("loc.ui.loot.bag_full_banner")}
        </p>
      ) : null}
      <Notices notices={view.notices} />
      <ul className="hud-loot__list">
        {drops.map((d) => (
          <LootRow key={d.dropId} drop={d} nowMs={nowMs} bagFull={view.bagFull} pending={pending.has(d.dropId)} urgent={urgent.includes(d)} onPick={onPick} />
        ))}
      </ul>
    </Shell>
  );
}

export function LootList({ view, now, onPick, onPickAll }: LootListProps): ReactElement | null {
  const nowMs = useNow(now, view.phase === "ready" && view.drops.length > 0);
  switch (view.phase) {
    case "loading":
      return <Shell phase="loading">{<p className="hud-loot__state">{tl("loc.ui.loot.loading")}</p>}</Shell>;
    case "error":
      return <Shell phase="error">{<p className="hud-loot__state" role="alert">{view.errorText}</p>}</Shell>;
    case "disabled":
      return <Shell phase="disabled">{<p className="hud-loot__state">{view.disabledReason}</p>}</Shell>;
    case "ready":
      return <ReadyList view={view} nowMs={nowMs} onPick={onPick} onPickAll={onPickAll} />;
  }
}
