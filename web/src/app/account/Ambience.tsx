import { useEffect, useMemo, useState, type CSSProperties, type ReactElement } from "react";
import { useImageAsset } from "../../assets/react";
import { LOGIN_LOGO_ID } from "./AccountBrand";
import config from "./ambience-config.json";
import { debugIntervalS, makePetals, makeParticles, nextDelayMs, type IntervalRange } from "./ambience-motion";
import "./ambience.css";

// 登录、选角、建角背景上的动态氛围：只用 CSS 动画（transform 与 opacity），随机出现的流星与扫光各用一个定时器。
// 颜色全在 tokens 的 --amb-*；参数全在 ambience-config.json。页面不可见时（paused）定时器停、动画暂停。

type Vars = CSSProperties & Record<`--${string}`, string | number>;

/** 每隔随机一段时间加一次的计数；paused 或没开时不排定时器。 */
export function useRandomTicks(range: IntervalRange, active: boolean, rand: () => number): number {
  const [tick, setTick] = useState(0);
  const { minIntervalS, maxIntervalS } = range;
  useEffect(() => {
    if (!active) return;
    const debug = debugIntervalS(window.location.hash, __SHJ_DEV_PAGES__);
    const r: IntervalRange = debug === null ? { minIntervalS, maxIntervalS } : { minIntervalS: debug, maxIntervalS: debug };
    let id = 0;
    const arm = (): void => {
      id = window.setTimeout(() => {
        setTick((n) => n + 1);
        arm();
      }, nextDelayMs(r, rand));
    };
    arm();
    return () => window.clearTimeout(id);
  }, [active, minIntervalS, maxIntervalS, rand]);
  return tick;
}

const pct = (n: number): string => `${n}%`;

interface MistProps {
  readonly layers: readonly { readonly bottomPct: number; readonly heightPct: number; readonly periodS: number; readonly opacity: number; readonly reverse: boolean }[];
}

function Mist({ layers }: MistProps): ReactElement {
  return (
    <>
      {layers.map((l, i) => (
        <span
          key={i}
          className="amb__mist"
          data-reverse={l.reverse}
          style={{ "--amb-bottom": pct(l.bottomPct), "--amb-h": pct(l.heightPct), "--amb-period": `${l.periodS}s`, "--amb-op": l.opacity } as Vars}
        />
      ))}
    </>
  );
}

function Meteor({ active, rand }: { readonly active: boolean; readonly rand: () => number }): ReactElement | null {
  const m = config.login.meteor;
  const tick = useRandomTicks(m, active, rand);
  const pos = useMemo(
    () => ({
      left: m.zone.leftPct + (m.zone.rightPct - m.zone.leftPct) * rand(),
      top: m.zone.topPct + (m.zone.bottomPct - m.zone.topPct) * rand(),
    }),
    // 每次出现换一个位置。
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [tick],
  );
  if (tick === 0) return null;
  const style = { left: pct(pos.left), top: pct(pos.top), "--amb-angle": `${m.angleDeg}deg`, "--amb-len": `${m.lengthVw}vw`, "--amb-dur": `${m.durationMs}ms` } as Vars;
  return <span key={tick} className="amb__meteor" style={style} />;
}

function LoginLayers({ paused, rand }: { readonly paused: boolean; readonly rand: () => number }): ReactElement {
  const c = config.login;
  const sparks = useMemo(() => makeParticles(c.particles), [c.particles]);
  const j = c.jade;
  return (
    <>
      <span className="amb__jade" style={{ left: pct(j.leftPct), top: pct(j.topPct), width: pct(j.widthPct), height: pct(j.heightPct), "--amb-period": `${j.periodS}s` } as Vars} />
      <Mist layers={c.mist} />
      {sparks.map((s, i) => (
        <span
          key={i}
          className="amb__spark"
          data-gold={s.gold}
          style={{ left: pct(s.leftPct), top: pct(s.topPct), "--amb-rise": `${s.riseVh}vh`, "--amb-drift": `${s.driftVw}vw`, "--amb-dur": `${s.durationS}s`, "--amb-delay": `${s.delayS}s`, "--amb-size": `calc(${s.sizeU} * var(--u))` } as Vars}
        />
      ))}
      <Meteor active={!paused} rand={rand} />
    </>
  );
}

function RosterLayers(): ReactElement {
  const c = config.roster;
  const petals = useMemo(() => makePetals(c.petals), [c.petals]);
  const l = c.lantern;
  return (
    <>
      <Mist layers={c.mist} />
      <span className="amb__lantern" style={{ left: pct(l.leftPct), top: pct(l.topPct), width: pct(l.sizePct), "--amb-period": `${l.periodS}s` } as Vars} />
      {petals.map((p, i) => (
        <span
          key={i}
          className="amb__petal"
          style={{ left: pct(p.leftPct), "--amb-fall": `${p.fallVh}vh`, "--amb-drift": `${p.driftVw}vw`, "--amb-dur": `${p.durationS}s`, "--amb-delay": `${p.delayS}s`, "--amb-size": `calc(${p.sizeU} * var(--u))`, "--amb-spin": `${p.spinDeg}deg` } as Vars}
        />
      ))}
    </>
  );
}

interface AmbienceProps {
  readonly scene: "login" | "roster";
  readonly paused: boolean;
  /** 随机源；测试注入。界面装饰不走玩法随机流。 */
  readonly rand?: () => number;
}

export function Ambience({ scene, paused, rand = Math.random }: AmbienceProps): ReactElement {
  return (
    <div className="amb" data-scene={scene} data-paused={paused} aria-hidden="true">
      {scene === "login" ? <LoginLayers paused={paused} rand={rand} /> : <RosterLayers />}
    </div>
  );
}

/** 标志扫光：叠在标志图上的斜向亮带，用标志图当遮罩，只在标志图已就绪时出现；每隔 6 到 10 秒一次。 */
export function LogoSweep({ paused, rand = Math.random }: { readonly paused: boolean; readonly rand?: () => number }): ReactElement | null {
  const asset = useImageAsset(LOGIN_LOGO_ID);
  const ready = asset.status === "ready" && !asset.placeholder;
  const s = config.login.logoSweep;
  const tick = useRandomTicks(s, ready && !paused, rand);
  if (!ready || asset.status !== "ready") return null;
  const style = { "--amb-mask": `url("${asset.value.src}")`, "--amb-dur": `${s.durationMs}ms` } as Vars;
  return (
    <span className="amb-sweep" style={style} aria-hidden="true">
      {tick > 0 ? <span key={tick} className="amb-sweep__band" /> : null}
    </span>
  );
}
