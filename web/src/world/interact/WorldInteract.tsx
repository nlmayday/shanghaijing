// 任务交互按钮（P2-S07f）：角色走到在等交互的点旁（interact-model），技能栏上方出“[F] 调查”；按交互键或点按钮发 InteractRequest。
// 只决定显不显示与发意图；距离、条件由服务端判，被拒按错误码提示，任务进度等服务端同步。
import { useEffect, useRef, useState, useSyncExternalStore, type ReactElement } from "react";
import { lookupCopy } from "../../i18n";
import { errorCopyKey } from "../../i18n/errors";
import { th } from "../../i18n/hud";
import { rectById } from "../../app/panels/hud/hud-layout";
import { cssNumbers } from "../../ui/css-vars";
import type { InteractCommands } from "./interact-commands";
import type { NearInteract } from "./interact-model";
import "./interact.css";

export interface InteractSource {
  /** 现在身边最近的、在等交互的点；没有为 null。 */
  near(): NearInteract | null;
}

export interface WorldInteractProps {
  readonly source: InteractSource;
  readonly commands: InteractCommands;
  /** 交互键（改键后的键码）。 */
  readonly keys: readonly string[];
  readonly onNotice: (text: string) => void;
}

/** 重新取身边交互点的间隔（毫秒，界面参数）。 */
const POLL_MS = 200;

const keyLabel = (code: string | undefined): string => (code === undefined ? "" : code.replace(/^Key|^Digit/u, ""));

const typing = (target: EventTarget | null): boolean => target instanceof HTMLElement && (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName));

function useNear(source: InteractSource): NearInteract | null {
  const [near, setNear] = useState(() => source.near());
  useEffect(() => {
    const id = window.setInterval(() => {
      const next = source.near();
      setNear((prev) => (prev?.markerId === next?.markerId ? prev : next));
    }, POLL_MS);
    return () => window.clearInterval(id);
  }, [source]);
  return near;
}

export function WorldInteract({ source, commands, keys, onNotice }: WorldInteractProps): ReactElement | null {
  const near = useNear(source);
  const state = useSyncExternalStore(commands.subscribe, commands.get);
  const lastError = useRef(state.lastError);
  useEffect(() => {
    if (state.lastError === null || state.lastError === lastError.current) return;
    lastError.current = state.lastError;
    onNotice(lookupCopy(errorCopyKey(state.lastError.code)));
  }, [state.lastError, onNotice]);
  // P2-A19：顺序错误、本组重置时提示一次（每次重置是新对象）。
  const lastReset = useRef(state.lastReset);
  useEffect(() => {
    if (state.lastReset === null || state.lastReset === lastReset.current) return;
    lastReset.current = state.lastReset;
    onNotice(th("loc.ui.hud.interact.order_reset"));
  }, [state.lastReset, onNotice]);
  useEffect(() => {
    if (near === null) return undefined;
    const onKey = (e: KeyboardEvent): void => {
      if (e.repeat || !keys.includes(e.code) || typing(e.target)) return;
      e.preventDefault();
      commands.interact(near.markerId);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [near, keys, commands]);
  if (near === null) return null;
  const rect = rectById("interact");
  const busy = state.pendingMarkerId !== null;
  return (
    <div data-viewport="hud-pc" className="world-interact-layer">
      <div className="hud__slot" data-anchor={rect.anchor} style={cssNumbers({ "--hx": rect.x, "--hy": rect.y, "--hw": rect.w, "--hh": rect.h })}>
        <button type="button" className="world-interact" data-testid="world-interact" aria-disabled={busy ? "true" : undefined} onClick={busy ? undefined : () => commands.interact(near.markerId)}>
          <span className="world-interact__key">{keyLabel(keys[0])}</span>
          <span>{th("loc.ui.hud.interact")}</span>
        </button>
      </div>
    </div>
  );
}
