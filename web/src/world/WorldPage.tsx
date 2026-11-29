import { useEffect, useRef, useState, type ReactElement } from "react";
import { t } from "../i18n";
import { cssNumbers } from "../ui/css-vars";
import { Toast } from "../ui/Toast";
import type { WorldFeed } from "./feed";
import type { JoystickState } from "./input/joystick";
import { loadBake } from "./load-bake";
import { createMockFeed } from "./mock-feed";
import { readDocumentPalette } from "./scene/palette";
import { createWorldSession, type SessionNotice, type WorldSession } from "./session";
import "./world.css";

interface DebugStats {
  readonly fps: number;
  readonly units: number;
  readonly x: number;
  readonly y: number;
}

/** P1 只有青丘外围一张图。 */
const MAP_ID = "w01";
const DEBUG_REFRESH_MS = 250;
/** 模拟源的怪物数（看帧率用）：默认、上限、步长。可用 #/world?units=200 指定初值。 */
const UNITS_DEFAULT = 20;
const UNITS_MAX = 400;
const UNITS_STEP = 10;

function initialUnits(): number {
  const q = new URLSearchParams(window.location.hash.split("?")[1] ?? "");
  const n = Number(q.get("units"));
  return Number.isInteger(n) && n >= 0 && n <= UNITS_MAX ? n : UNITS_DEFAULT;
}
const NOTICE_MS = 2500;
const NOTICE_COPY = {
  unreachable: "loc.ui.world.unreachable",
  "path-failed": "loc.ui.world.path_failed",
  "map-mismatch": "loc.ui.world.map_mismatch",
} as const satisfies Record<SessionNotice, string>;

function useNotice(): [SessionNotice | null, (n: SessionNotice) => void] {
  const [notice, setNotice] = useState<SessionNotice | null>(null);
  const timer = useRef(0);
  const show = (n: SessionNotice): void => {
    setNotice(n);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setNotice(null), NOTICE_MS);
  };
  return [notice, show];
}

// 世界模块（懒加载，PixiJS 只在这个分包里）。数据源：服务端世界下行接入前用模拟源（createMockFeed），
// 它走与真实下行相同的状态层入口。
export default function WorldPage(): ReactElement {
  const hostRef = useRef<HTMLDivElement>(null);
  const baseRef = useRef<HTMLDivElement>(null);
  const knobRef = useRef<HTMLDivElement>(null);
  const [stats, setStats] = useState<DebugStats>({ fps: 0, units: 0, x: 0, y: 0 });
  const [stick, setStick] = useState<JoystickState | null>(null);
  const [failed, setFailed] = useState(false);
  const [notice, showNotice] = useNotice();
  const [units, setUnits] = useState(initialUnits);
  const [zones, setZones] = useState(true);
  const sessionRef = useRef<WorldSession | null>(null);
  const feedRef = useRef<WorldFeed | null>(null);

  useEffect(() => {
    const host = hostRef.current;
    const base = baseRef.current;
    const knob = knobRef.current;
    if (!host || !base || !knob) return undefined;
    let session: WorldSession | null = null;
    let feed: WorldFeed | null = null;
    let cancelled = false;
    let timer = 0;
    const joystickSizes = { baseDiameterPx: base.offsetWidth, knobDiameterPx: knob.offsetWidth };
    const hooks = { onNotice: showNotice, onJoystick: setStick };
    loadBake(MAP_ID)
      .then(async (bake) => {
        feed = createMockFeed(bake, units);
        feedRef.current = feed;
        const s = await createWorldSession(host, { bake, feed, palette: readDocumentPalette(), joystickSizes, hooks });
        if (cancelled) return s.destroy();
        session = s;
        sessionRef.current = s;
        timer = window.setInterval(() => {
          const p = s.position();
          setStats({ fps: Math.round(s.scene.app.ticker.FPS), units: s.unitCount(), x: p.x, y: p.y });
        }, DEBUG_REFRESH_MS);
        return undefined;
      })
      .catch((err: unknown) => {
        console.error("[world] scene failed", err);
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
      window.clearInterval(timer);
      session?.destroy();
      feed?.dispose();
      sessionRef.current = null;
      feedRef.current = null;
    };
    // showNotice 只在挂载时取一次即可：它内部只调用 setState。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <main className="world">
      <div ref={hostRef} className="world__canvas" data-testid="world-canvas" />
      <div
        ref={baseRef}
        className="world__stick"
        data-active={stick?.active ?? false}
        style={cssNumbers({
          "--stick-x": stick?.originX ?? 0,
          "--stick-y": stick?.originY ?? 0,
          "--knob-x": stick?.knobX ?? 0,
          "--knob-y": stick?.knobY ?? 0,
        })}
        aria-hidden="true"
      >
        <div ref={knobRef} className="world__knob" />
      </div>
      <div className="world__debug" data-testid="world-debug" data-x={stats.x.toFixed(2)} data-y={stats.y.toFixed(2)}>
        <span>{t("loc.ui.world.fps", { fps: stats.fps })}</span>
        <span>{t("loc.ui.world.units", { count: stats.units })}</span>
        <label className="world__units">
          <span>{t("loc.ui.world.unit_count")}</span>
          <input
            type="range"
            min={0}
            max={UNITS_MAX}
            step={UNITS_STEP}
            value={units}
            data-testid="world-units"
            onChange={(e) => {
              const n = Number(e.target.value);
              setUnits(n);
              feedRef.current?.setMonsterCount?.(n);
            }}
          />
        </label>
        <label className="world__units">
          <span>{t("loc.ui.world.zones")}</span>
          <input
            type="checkbox"
            checked={zones}
            data-testid="world-zones"
            onChange={(e) => {
              setZones(e.target.checked);
              sessionRef.current?.setZonesVisible(e.target.checked);
            }}
          />
        </label>
        <span>{t("loc.ui.world.position", { x: stats.x.toFixed(1), y: stats.y.toFixed(1) })}</span>
        <span>{t("loc.ui.world.simulated")}</span>
      </div>
      {notice ? (
        <div className="world__notice">
          <Toast kind="warn" text={t(NOTICE_COPY[notice])} />
        </div>
      ) : null}
      {failed ? <p className="world__error">{t("loc.ui.world.failed")}</p> : null}
      <a className="world__back" href="#/">
        {t("loc.ui.app.back_home")}
      </a>
    </main>
  );
}
