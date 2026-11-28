import { useEffect, useRef, useState, type ReactElement } from "react";
import { t } from "../i18n";
import whitebox from "./data/whitebox-qh.json";
import { parseWhiteboxMap } from "./map";
import { readDocumentPalette } from "./scene/palette";
import { createWorldScene, type WorldScene } from "./scene/world-scene";
import "./world.css";

interface DebugStats {
  readonly fps: number;
  readonly units: number;
}

const DEBUG_REFRESH_MS = 500;

// 世界原型（懒加载，PixiJS 只在这个分包里）。P0 只读本地假数据，不联网。
export default function WorldPage(): ReactElement {
  const hostRef = useRef<HTMLDivElement>(null);
  const [stats, setStats] = useState<DebugStats>({ fps: 0, units: 0 });
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return undefined;
    let scene: WorldScene | null = null;
    let cancelled = false;
    let timer = 0;
    createWorldScene(host, parseWhiteboxMap(whitebox), readDocumentPalette())
      .then((s) => {
        if (cancelled) {
          s.destroy();
          return;
        }
        scene = s;
        timer = window.setInterval(() => {
          setStats({ fps: Math.round(s.app.ticker.FPS), units: s.layers.units.children.length });
        }, DEBUG_REFRESH_MS);
      })
      .catch((err: unknown) => {
        console.error("[world] scene failed", err);
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
      window.clearInterval(timer);
      scene?.destroy();
    };
  }, []);

  return (
    <main className="world">
      <div ref={hostRef} className="world__canvas" data-testid="world-canvas" />
      <div className="world__debug" data-testid="world-debug">
        <span>{t("loc.ui.world.fps", { fps: stats.fps })}</span>
        <span>{t("loc.ui.world.units", { count: stats.units })}</span>
      </div>
      {failed ? <p className="world__error">{t("loc.ui.world.failed")}</p> : null}
      <a className="world__back" href="#/">
        {t("loc.ui.app.back_home")}
      </a>
    </main>
  );
}
