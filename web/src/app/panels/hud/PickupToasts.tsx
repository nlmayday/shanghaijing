// 拾取提示（总指挥 2026-12-14，12-15 改醒目）：成功拾取后技能栏上方显示“获得 X ×N”，深色底，名称品质色、数量白色，停留约 2.5 秒后淡出，最多 3 行，
// 同物连续拾取合并为一行（合并与到期在 pickup-toasts.ts；这里按 HUD 轮询间隔读一次）。
import { useEffect, useState, type CSSProperties, type ReactElement } from "react";
import { th } from "../../../i18n/hud";
import hudConfig from "./hud-config.json";
import lootConfig from "../loot/loot-config.json";
import type { GainToast } from "./pickup-toasts";
import "./pickup-toast.css";

export interface PickupToastsProps {
  readonly read: () => readonly GainToast[];
}

const same = (a: readonly GainToast[], b: readonly GainToast[]): boolean => a.length === b.length && a.every((t, i) => t.id === b[i]?.id && t.count === b[i]?.count);

function usePolled(read: () => readonly GainToast[]): readonly GainToast[] {
  const [list, setList] = useState(read);
  useEffect(() => {
    const id = setInterval(() => setList((prev) => {
      const next = read();
      return same(prev, next) ? prev : next;
    }), hudConfig.pollMs);
    return () => clearInterval(id);
  }, [read]);
  return list;
}

export function PickupToasts({ read }: PickupToastsProps): ReactElement | null {
  const list = usePolled(read);
  if (list.length === 0) return null;
  return (
    <ul className="hud-pickup-toasts" data-testid="hud-pickup-toasts" role="status" aria-live="polite">
      {list.map((t) => (
        // 数量变了换 key，淡出动画从头算（合并后重新停留）。
        <li
          key={`${t.id}-${t.count}`}
          className="hud-pickup-toast"
          data-quality={t.quality ?? undefined}
          style={{ "--toast-color": t.quality === null ? undefined : `var(--q-${t.quality})`, "--toast-ms": `${lootConfig.toast.ms}ms` } as CSSProperties}
        >
          {th("loc.ui.hud.pickup_toast_prefix")}{" "}
          <span className="hud-pickup-toast__name">{t.name}</span>{" "}
          <span className="hud-pickup-toast__count">{th("loc.ui.hud.pickup_toast_count", { count: t.count })}</span>
        </li>
      ))}
    </ul>
  );
}
