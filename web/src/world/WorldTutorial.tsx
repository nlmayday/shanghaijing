// 新手引导接进世界页（P2-B15；14 §7；DEC-2026-157）：当前一步取自世界状态（SelfState.tutorial 与 TutorialStepUpdate），
// 强制教学时 HUD 只显示这一步的元素；世界标记按当前镜头投影、跟着镜头走。一键跳过走资产命令 TUTORIAL_SKIP，
// 单项跳过走世界命令；结果都以服务端随后下发的 TutorialStepUpdate 为准，客户端不自己推进步骤。
import { useEffect, useMemo, useReducer, useRef, useSyncExternalStore, type ReactElement } from "react";
import type { HudElement } from "../app/panels/hud/hud-elements";
import { TutorialOverlay } from "../app/panels/tutorial/TutorialOverlay";
import type { EmptyHud, MarkerProjector } from "../app/panels/tutorial/TutorialMarks";
import { currentStep, useHudWhitelist, type TutorialView } from "../app/panels/tutorial/tutorial-model";
import type { TutorialStepUpdate } from "../gen/shj/v1/world_progress_pb";
import { hasCopy, lookupCopy } from "../i18n";
import { errorCopyKey } from "../i18n/errors";
import type { AssetSession } from "../state/asset";
import { useAssetCommand } from "../state/asset/react";
import { tutorialSkipSpec } from "../state/asset/tutorial-skip";
import type { UiTelemetry } from "../telemetry/ui-events";
import type { TutorialCommands } from "./tutorial-commands";
import { createFlowTracker } from "./tutorial-telemetry";
import { tutorialViewOf, withPersonalDrop } from "./tutorial-view";
import type { PersonalDropState } from "./ground-loot";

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

/** 有世界标记时每帧重画一次，让光圈跟着镜头走。 */
function useFrameWhile(active: boolean): void {
  const [, tick] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    if (!active) return undefined;
    let id = requestAnimationFrame(function loop() {
      tick();
      id = requestAnimationFrame(loop);
    });
    return () => cancelAnimationFrame(id);
  }, [active]);
}

function useFlowTelemetry(view: TutorialView, telemetry: UiTelemetry): void {
  const tracker = useMemo(() => createFlowTracker((e) => telemetry.emit(e)), [telemetry]);
  const step = currentStep(view);
  useEffect(() => tracker.observe(step, performance.now()), [tracker, step]);
}

export interface WorldTutorialProps {
  readonly view: TutorialView;
  readonly project: MarkerProjector;
  readonly session: AssetSession;
  readonly commands: TutorialCommands;
  readonly telemetry: UiTelemetry;
  /** 单项跳过被拒时的提示（世界页的短暂提示条）。 */
  readonly onNotice: (text: string) => void;
  /** 哪些 HUD 元素当前空着：空着的不画高亮框（总指挥 2026-12-26）。 */
  readonly emptyHud?: EmptyHud;
}

/** 内容会出现又消失的元素：步骤里框着它们时每帧重看一次，内容一出现就框上。 */
const MAY_BE_EMPTY: ReadonlySet<HudElement> = new Set<HudElement>(["target", "loot"]);

export function WorldTutorial({ view, project, session, commands, telemetry, onNotice, emptyHud }: WorldTutorialProps): ReactElement | null {
  const step = currentStep(view);
  const spec = useMemo(() => tutorialSkipSpec(step?.flowId ?? ""), [step?.flowId]);
  const skip = useAssetCommand(session, spec);
  const cmd = useSyncExternalStore(commands.subscribe, commands.get);
  const lastError = useRef(cmd.lastError);
  useEffect(() => {
    if (cmd.lastError !== null && cmd.lastError !== lastError.current) onNotice(lookupCopy(errorCopyKey(cmd.lastError.code)));
    lastError.current = cmd.lastError;
  }, [cmd.lastError, onNotice]);
  useFlowTelemetry(view, telemetry);
  useFrameWhile(step?.highlights.some((h) => h.kind === "world" || (emptyHud !== undefined && h.kind === "hud" && MAY_BE_EMPTY.has(h.element))) ?? false);
  if (step === null) return null;
  return (
    <TutorialOverlay
      view={view}
      projectMarker={project}
      {...(emptyHud !== undefined ? { emptyHud } : {})}
      skipPending={skip.button.state === "pending"}
      {...(skip.button.state === "error" ? { skipError: skip.button.errorText } : {})}
      onFlowProgressed={() => undefined}
      onSkipForced={skip.submit}
      onSkipOptional={(flowId) => commands.skipItem(flowId)}
    />
  );
}
