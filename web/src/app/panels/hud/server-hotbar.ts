// 快捷栏布局按角色存服务端（P2-C17，P2-B16）：读 HotbarView，保存发 HotbarWrite（整份替换，期望版本 target hotbar）。
// 写命令在途时 load 返回刚提交的布局：这是标明的本地预测（快捷栏布局是界面偏好，不是资产），连续拖放时后一次基于前一次改，
// 不丢改动；了结后回到服务端视图，失败时预测随之撤掉。视图到达前读本地存的布局。
// 迁移（总指挥 2026-12-26）：视图第一次到达且服务端从未写过（version 0）时，把本地存的布局写上去一次；服务端已有就以服务端为准。
import type { HotbarView } from "../../../gen/shj/v1/asset_pb";
import type { HotbarSlotInput } from "../../../state/asset/settings-commands";
import { validateLayout, type HotbarCell, type HotbarLayout, type HotbarStorage, type HotbarStore } from "./hotbar-layout";

export interface ServerHotbarDeps {
  readonly view: () => HotbarView | null;
  readonly subscribe: (listener: () => void) => () => void;
  /** 发 HotbarWrite（期望版本由写连接按当前视图取）。 */
  readonly send: (slots: readonly HotbarSlotInput[]) => void;
  /** 写命令在途或排队中。 */
  readonly busy: () => boolean;
  /** 视图到达前的本地布局，也是迁移的来源。 */
  readonly local: HotbarStore;
  readonly storage: HotbarStorage | null;
  readonly roleId: string;
}

export interface ServerHotbarStore extends HotbarStore {
  readonly dispose: () => void;
}

const MIGRATED_PREFIX = "shj.hotbar.migrated.";

function cellOf(s: HotbarView["slots"][number]): HotbarCell | null {
  if (s.entry.case === "skillId") return { bar: s.bar, slot: s.slot, entry: { kind: "skill", skillId: s.entry.value } };
  if (s.entry.case === "itemTemplateId") return { bar: s.bar, slot: s.slot, entry: { kind: "item", itemTemplateId: s.entry.value } };
  return null;
}

function layoutOf(view: HotbarView, fallback: HotbarLayout): HotbarLayout {
  return {
    version: Number(view.version),
    barCount: view.barCount > 0 ? view.barCount : fallback.barCount,
    slotsPerBar: view.slotsPerBar > 0 ? view.slotsPerBar : fallback.slotsPerBar,
    slots: view.slots.map(cellOf).filter((c): c is HotbarCell => c !== null),
  };
}

const wireOf = (slots: readonly HotbarCell[]): readonly HotbarSlotInput[] =>
  slots.map((c) => ({ bar: c.bar, slot: c.slot, entry: c.entry.kind === "skill" ? { case: "skillId", value: c.entry.skillId } : { case: "itemTemplateId", value: c.entry.itemTemplateId } }));

function migratedFlag(storage: HotbarStorage | null, roleId: string): { readonly done: () => boolean; readonly mark: () => void } {
  const key = `${MIGRATED_PREFIX}${roleId}`;
  return {
    done: () => {
      try {
        return storage?.getItem(key) === "1";
      } catch {
        return false;
      }
    },
    mark: () => {
      try {
        storage?.setItem(key, "1");
      } catch {
        // 记不下就下次再判断：服务端写过以后 version > 0，不会重复上传。
      }
    },
  };
}

export function createServerHotbarStore(deps: ServerHotbarDeps): ServerHotbarStore {
  const migrated = migratedFlag(deps.storage, deps.roleId);
  let shown: { readonly view: HotbarView; readonly layout: HotbarLayout } | null = null;
  let predicted: HotbarLayout | null = null;

  const fromView = (view: HotbarView): HotbarLayout => {
    if (shown?.view !== view) shown = { view, layout: layoutOf(view, deps.local.load()) };
    return shown.layout;
  };

  const load = (): HotbarLayout => {
    const view = deps.view();
    if (view === null) return deps.local.load();
    if (predicted !== null && deps.busy()) return predicted;
    predicted = null;
    return fromView(view);
  };

  const watch = (): void => {
    const view = deps.view();
    if (view === null || migrated.done()) return;
    migrated.mark();
    const local = deps.local.load();
    if (view.version !== 0n || local.slots.length === 0) return;
    // 上传期间先显示本地布局，免得栏先变空再回来。
    predicted = { ...local, version: 0 };
    deps.send(wireOf(local.slots));
  };
  const stop = deps.subscribe(watch);
  watch();

  return {
    dispose: stop,
    load,
    save(layout, expectedVersion) {
      const view = deps.view();
      if (view === null) return deps.local.save(layout, expectedVersion);
      const current = load();
      if (expectedVersion !== current.version) return { kind: "stale", layout: current };
      const bounded = { ...layout, barCount: current.barCount, slotsPerBar: current.slotsPerBar };
      if (validateLayout(bounded) !== "ok") return { kind: "invalid" };
      predicted = { ...bounded, version: current.version };
      deps.send(wireOf(bounded.slots));
      return { kind: "ok", layout: predicted };
    },
    subscribe: (listener) => deps.subscribe(listener),
  };
}
