// 新手引导的当前一步（P2-B15）：世界页常驻的那一小段（给 HUD 的可见元素白名单）；教学面板本身在 WorldTutorial 分包里，按需加载。
import { useMemo, useSyncExternalStore } from "react";
import type { HudElement } from "../app/panels/hud/hud-elements";
import type { MarkerProjector } from "../app/panels/tutorial/TutorialMarks";
import { useHudWhitelist, type TutorialView } from "../app/panels/tutorial/tutorial-model";
import type { TutorialStepUpdate } from "../gen/shj/v1/world_progress_pb";
import { hasCopy } from "../i18n";
import type { PersonalDropState } from "./ground-loot";
import { tutorialViewOf, withPersonalDrop } from "./tutorial-view";

export interface TutorialSource {
  readonly read: () => TutorialStepUpdate | null;
  readonly subscribe: (listener: () => void) => () => void;
  readonly project: MarkerProjector;
  /** 脚边自己的专属掉落（ISS-331 教学武器）与是否已拾取；在地上时教学高亮指向它，确认已拾取时换提示变体。 */
  readonly personalDrop?: () => PersonalDropState;
}

const dropKeyOf = (st: PersonalDropState | undefined): string => {
  const d = st?.drop ?? null;
  return d === null ? (st?.picked === true ? "picked" : "") : `${d.dropId}|${d.x}|${d.y}`;
};

const NONE: TutorialSource = { read: () => null, subscribe: () => () => undefined, project: () => null };

/** 当前教学的面板数据与给 HUD 的可见元素白名单（undefined＝不限制）。 */
export function useWorldTutorial(source: TutorialSource | null): { readonly view: TutorialView; readonly visible: readonly HudElement[] | undefined } {
  const src = source ?? NONE;
  const update = useSyncExternalStore(src.subscribe, src.read);
  const dropKey = useSyncExternalStore(src.subscribe, () => dropKeyOf(src.personalDrop?.()));
  const view = useMemo(() => {
    const st = dropKey === "" ? undefined : src.personalDrop?.();
    return withPersonalDrop(tutorialViewOf(update), st?.drop ?? null, hasCopy, st?.picked === true);
  }, [update, dropKey, src]);
  return { view, visible: useHudWhitelist(view) };
}

