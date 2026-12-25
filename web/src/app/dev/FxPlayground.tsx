import "../../i18n/gallery-copy";
import { useEffect, useRef, useState, type ReactElement } from "react";
import { loadBake } from "../../world/load-bake";
import { setNameCopy } from "../../world/scene/overhead-label";
import { readDocumentDamagePalette, readDocumentLootPalette, readDocumentPalette } from "../../world/scene/palette";
import { createWorldSession, type SessionLoot, type WorldSession } from "../../world/session";
import type { BakedMap } from "../../world/predict";
import { groundLootOf } from "../../world/scene/loot-labels";
import lootConfig from "../panels/loot/loot-config.json";
import { lootWorldCopy } from "../panels/loot/loot-world-copy";
import { sampleLootDrops } from "./gallery-loot-samples";
import { createScriptedFeed, type ScriptedFeed } from "../../world/testing/scripted-feed";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import type { RenderQuality } from "../../world/scene/telegraph-style";
import "../../world/world.css";
import "./fx-playground.css";

// 技能表现试验页（P1-F03，只在开发构建里）：真实世界场景加脚本化世界源，
// ?quality=low 切到低画质档；?loot=1 放几件示例掉落（P2-C13）。把剑修 8 个技能逐个放一遍，预警、施放、命中与受击反馈都走世界里的同一套代码。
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
        feed = createScriptedFeed(bake, { closeDummy: stackParam(window.location.hash), questPoints: questParam(window.location.hash), affixes: affixParam(window.location.hash) });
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
          ...(lootParam(window.location.hash) ? { loot: sampleLoot(bake) } : {}),
        });
        if (cancelled) return s.destroy();
        session = s;
        feedRef.current = feed;
        if (affixParam(window.location.hash)) startWarningLoop(feed);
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
      stopWarningLoop(feed);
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

/** #/dev/fx?loot=1：在出生点四周放几件示例掉落（P2-C13 截图用），不带时不画，不影响技能表现截图。 */
/** #/dev/fx?stack=1：贴身示例，名字条错开（见 scripted-feed 的 CLOSE_DUMMY_OFFSET）。 */
function stackParam(hash: string): boolean {
  return new URLSearchParams(hash.split("?")[1] ?? "").get("stack") === "1";
}

/** #/dev/fx?quest=1：自己带一条进行中的交互任务，脚下一处、前方远处一处（任务交互点光圈截图用）。 */
const QUEST_POINTS = [
  { dx: 0, dy: 0 },
  { dx: 6, dy: -4 },
] as const;

function questParam(hash: string): readonly { dx: number; dy: number }[] {
  return new URLSearchParams(hash.split("?")[1] ?? "").get("quest") === "1" ? QUEST_POINTS : [];
}

/** #/dev/fx?affix=1：前两只怪带异种词缀（稀有·回响、精英·裂地），脚下循环出地面预警（P2-C23、C24 样式验收）。 */
function affixParam(hash: string): boolean {
  return new URLSearchParams(hash.split("?")[1] ?? "").get("affix") === "1";
}

/** 地面预警每 WARNING_LOOP_MS 出一轮，每轮 WARNING_LEAD_MS 后落地（表现样例，不是玩法数值）。 */
const WARNING_LOOP_MS = 4000;
const WARNING_LEAD_MS = 3000;
const warningLoops = new WeakMap<ScriptedFeed, ReturnType<typeof setInterval>>();

function startWarningLoop(feed: ScriptedFeed): void {
  feed.groundWarnings(WARNING_LEAD_MS);
  warningLoops.set(feed, setInterval(() => feed.groundWarnings(WARNING_LEAD_MS), WARNING_LOOP_MS));
}

function stopWarningLoop(feed: ScriptedFeed | null): void {
  const h = feed === null ? undefined : warningLoops.get(feed);
  if (h !== undefined) clearInterval(h);
}

function lootParam(hash: string): boolean {
  return new URLSearchParams(hash.split("?")[1] ?? "").get("loot") === "1";
}

/** 示例掉落的时间每 LOOT_LOOP_MS 循环一次，倒计时走完后重新出现。 */
const LOOT_LOOP_MS = 120_000;
const MM_PER_M = 1000;

function sampleLoot(bake: BakedMap): SessionLoot {
  const spawn = bake.spawnPoints[0] ?? { xMm: bake.widthMm / 2, yMm: bake.heightMm / 2 };
  const t0 = performance.now();
  const drops = sampleLootDrops(t0).map((d) => groundLootOf(d, { x: spawn.xMm / MM_PER_M + d.dx, y: spawn.yMm / MM_PER_M + d.dy }));
  return {
    read: () => drops,
    now: () => t0 + ((performance.now() - t0) % LOOT_LOOP_MS),
    copy: lootWorldCopy,
    palette: readDocumentLootPalette(),
    urgentWarnMs: lootConfig.urgentWarnMs,
  };
}

/** 一个技能放完需要的时间：前摇加命中后的收尾（青冥剑阵还要等三跳）。 */
function skillSpanMs(feed: ScriptedFeed, id: string): number {
  const s = feed.skills.find((k) => k.id === id);
  const windup = s?.windupMs ?? 0;
  return id === "qmj_q2" ? windup + 4000 : windup + SETTLE_MS + 800;
}
