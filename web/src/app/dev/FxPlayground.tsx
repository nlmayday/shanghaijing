import { useEffect, useRef, useState, type ReactElement } from "react";
import { loadBake } from "../../world/load-bake";
import { setNameCopy } from "../../world/scene/overhead-label";
import { readDocumentDamagePalette, readDocumentPalette } from "../../world/scene/palette";
import { createWorldSession, type WorldSession } from "../../world/session";
import { createScriptedFeed, type ScriptedFeed } from "../../world/testing/scripted-feed";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import type { RenderQuality } from "../../world/scene/telegraph-style";
import "../../world/world.css";
import "./fx-playground.css";

// 技能表现试验页（P1-F03，只在开发构建里）：真实世界场景加脚本化世界源，
// ?quality=low 切到低画质档。把剑修 8 个技能逐个放一遍，预警、施放、命中与受击反馈都走世界里的同一套代码。
const MAP_ID = "w01";
const GAP_MS = 400;
const SETTLE_MS = 200;

export default function FxPlayground(): ReactElement {
  const hostRef = useRef<HTMLDivElement>(null);
  const feedRef = useRef<ScriptedFeed | null>(null);
  const [skills, setSkills] = useState<readonly string[]>([]);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const host = hostRef.current;
    if (host === null) return undefined;
    let cancelled = false;
    void import("../panels/hud/name-copy").then((m) => setNameCopy(m.hudNameCopy));
    let session: WorldSession | null = null;
    let feed: ScriptedFeed | null = null;
    loadBake(MAP_ID)
      .then(async (bake) => {
        feed = createScriptedFeed(bake);
        const s = await createWorldSession(host, {
          bake,
          feed,
          palette: readDocumentPalette(),
          damagePalette: readDocumentDamagePalette(),
          joystickSizes: { baseDiameterPx: 1, knobDiameterPx: 1 },
          hooks: { onNotice: () => undefined, onJoystick: () => undefined, onCombatChange: () => undefined },
          telemetry: createBufferedTelemetry(),
          latencyMs: () => 0,
          renderQuality: qualityParam(window.location.hash),
        });
        if (cancelled) return s.destroy();
        session = s;
        feedRef.current = feed;
        setSkills(feed.skills.map((k) => k.id));
        return undefined;
      })
      .catch((err: unknown) => {
        console.error("[fx-playground] failed", err);
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
      setNameCopy(null);
      session?.destroy();
      feed?.dispose();
      feedRef.current = null;
    };
  }, []);

  const playAll = (): void => {
    const feed = feedRef.current;
    if (feed === null) return;
    let at = 0;
    for (const id of skills) {
      window.setTimeout(() => feedRef.current?.play(id), at);
      at += skillSpanMs(feed, id) + GAP_MS;
    }
  };

  return (
    <main className="world fxp">
      <div ref={hostRef} className="world__canvas" data-testid="world-canvas" />
      <div className="fxp__bar" data-testid="fx-bar">
        {skills.map((id) => (
          <button key={id} type="button" className="fxp__btn" data-skill={id} onClick={() => feedRef.current?.play(id)}>
            {id}
          </button>
        ))}
        <button type="button" className="fxp__btn" data-skill="all" onClick={playAll}>
          all
        </button>
      </div>
      {failed ? <p className="world__error">failed</p> : null}
    </main>
  );
}

/** #/dev/fx?quality=low：低画质档（P2-C11 截图比对：低画质下预警仍然显示），默认高画质。 */
function qualityParam(hash: string): RenderQuality {
  return new URLSearchParams(hash.split("?")[1] ?? "").get("quality") === "low" ? "low" : "high";
}

/** 一个技能放完需要的时间：前摇加命中后的收尾（青冥剑阵还要等三跳）。 */
function skillSpanMs(feed: ScriptedFeed, id: string): number {
  const s = feed.skills.find((k) => k.id === id);
  const windup = s?.windupMs ?? 0;
  return id === "qmj_q2" ? windup + 4000 : windup + SETTLE_MS + 800;
}
