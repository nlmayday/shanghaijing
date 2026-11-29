// 世界会话的装配：烘焙地图 + 世界数据源（状态层）→ 预测、输入、场景显示、镜头跟随。
// 逻辑部分在 assemble.ts（不含 PixiJS，有单元测试）；这里只把它接到 PixiJS 场景与浏览器事件上。
import { createWorldController, type ControllerNotice } from "./assemble";
import { createZoomController, sceneZoomAt } from "./camera-zoom";
import protoConfig from "./data/proto-config.json";
import type { WorldFeed } from "./feed";
import { pickCycleTarget } from "./hud-source";
import { classSkillIdAt, type SkillUi } from "./hud-skills";
import type { AimPreview, SkillCast } from "../app/panels/hud/skill-types";
import { keyboardAim, previewGeometry, toWorldAim } from "./input/skill-aim";
import { createAimPreviewLayer } from "./scene/aim-preview";
import { skillDisplayOf } from "./skill-display";
import { bindDom } from "./input/bind-dom";
import combatConfig from "./input/combat-config.json";
import type { CombatInputState } from "./input/combat-input";
import { createJoystick, type JoystickSizes, type JoystickState } from "./input/joystick";
import { pickEntity } from "./input/pick";
import { buildNavGrid } from "./movement/navgrid";
import { whiteboxFromBake, type BakedMap, type CorrectionRecord } from "./predict";
import { screenToWorld } from "./projection";
import renderConfig from "./render-config.json";
import type { Palette } from "./scene/palette";
import { createWorldEntities } from "./scene/world-entities";
import { createWorldScene } from "./scene/world-scene";
import { getSpriteLoader } from "./sprites/sprite-loader";

export type SessionNotice = ControllerNotice | "map-mismatch";

export interface SessionHooks {
  readonly onNotice: (notice: SessionNotice) => void;
  readonly onJoystick: (state: JoystickState) => void;
  /** 选中、追击状态变化（HUD 借此立刻刷新目标框）。 */
  readonly onCombatChange: (state: CombatInputState) => void;
}

export interface SessionDeps {
  readonly bake: BakedMap;
  readonly feed: WorldFeed;
  readonly palette: Palette;
  readonly joystickSizes: JoystickSizes;
  readonly hooks: SessionHooks;
}

export interface WorldSession {
  readonly scene: Awaited<ReturnType<typeof createWorldScene>>;
  /** 自己的预测位置（米）。 */
  position(): { x: number; y: number };
  /** 当前选中的目标实体 ID。 */
  selected(): bigint | null;
  /** 目标切换：按离自己由近到远轮换，只选中不追击。 */
  cycleTarget(): void;
  /** 技能键：普攻键走追击，其余提交施放意图。 */
  castSkill(cast: SkillCast): void;
  /** 指向期间在地面画预览；null 或取消区上清除。 */
  previewAim(preview: AimPreview | null): void;
  /** 技能的等待与被拒状态（HUD 技能区显示用）。 */
  skillUi(): SkillUi;
  /** 当前显示的实体个数（含自己）。 */
  unitCount(): number;
  setZonesVisible(visible: boolean): void;
  corrections(): readonly CorrectionRecord[];
  destroy(): void;
}

export async function createWorldSession(host: HTMLElement, deps: SessionDeps): Promise<WorldSession> {
  const { bake, feed, palette, hooks } = deps;
  const spawn = bake.spawnPoints[0] ?? { id: "", xMm: bake.widthMm / 2, yMm: bake.heightMm / 2 };
  const map = whiteboxFromBake(bake, spawn);
  const scene = await createWorldScene(host, map, palette);
  const nav = buildNavGrid(map, protoConfig.pathing.cellSizeM);
  const now = (): number => performance.now();

  const controller = createWorldController({
    store: feed.store,
    bake,
    nav,
    sendIntent: (p) => feed.sendIntent(p),
    subscribeDownlink: (l) => feed.subscribeDownlink(l),
    now,
    notify: hooks.onNotice,
    onCombatChange: hooks.onCombatChange,
  });
  const entities = createWorldEntities({
    map,
    store: feed.store,
    sortLayer: scene.layers.units,
    objectLayer: scene.layers.objects,
    overlay: scene.layers.fx,
    loader: getSpriteLoader(),
    palette,
  });

  const aimLayer = createAimPreviewLayer(scene.layers.objects, palette);
  let position = { x: spawn.xMm / 1000, y: spawn.yMm / 1000 };
  const toWorldPoint = (clientX: number, clientY: number): { x: number; y: number } => {
    const l = scene.toLogical(clientX, clientY);
    return screenToWorld(l.sx, l.sy, 0);
  };

  const unbind = bindDom({
    host,
    input: controller.moveInput,
    joystick: createJoystick(protoConfig.joystick, deps.joystickSizes),
    toWorld: (cx, cy) => {
      const l = scene.toLogical(cx, cy);
      return screenToWorld(l.sx, l.sy, 0);
    },
    onJoystick: hooks.onJoystick,
    combat: {
      pick: (cx, cy) => {
        const l = scene.toLogical(cx, cy);
        return pickEntity(entities.pickCandidates(), l, combatConfig.pickBox);
      },
      attackKeys: combatConfig.attackKeys,
      skillKeys: combatConfig.skillKeys,
      skillKey: (index, pointer) => {
        const self = feed.store.get().self;
        const id = self === null ? undefined : classSkillIdAt(self, index);
        if (id === undefined) return;
        const aim = keyboardAim(pointer === null ? null : toWorldPoint(pointer.x, pointer.y), position, skillDisplayOf(id).rangeM);
        controller.skills.cast(id, aim);
      },
      clickEntity: (id) => controller.combat.clickEntity(id),
      attackKey: () => controller.combat.attackKey(),
      cancelTarget: () => controller.combat.cancelTarget(),
      directMove: () => controller.combat.directMove(),
    },
  });

  const zoom = createZoomController(renderConfig.sceneZoomTransitionMs);

  let mismatchReported = false;

  const frame = (): void => {
    const t = now();
    const dt = scene.app.ticker.deltaMS;
    controller.frame(dt, t);
    const state = feed.store.get();
    if (!mismatchReported && state.phase === "ready" && state.mapContentHash !== bake.contentHash) {
      mismatchReported = true;
      hooks.onNotice("map-mismatch");
    }
    const view = controller.selfView(t);
    if (view) position = { x: view.x, y: view.y };
    entities.frame(t, view, controller.combat.state().selected);
    zoom.setTarget(sceneZoomAt(map, position));
    zoom.tick(dt);
    scene.follow(position, zoom.current());
  };
  scene.app.ticker.add(frame);

  return {
    scene,
    position: () => position,
    selected: () => controller.combat.state().selected,
    cycleTarget() {
      const id = pickCycleTarget(feed.store.get(), position, controller.combat.state().selected);
      if (id !== null) controller.combat.select(id);
    },
    castSkill(cast) {
      const self = feed.store.get().self;
      if (self === null) return;
      if (cast.skillId === self.basicAttackSkillId) controller.combat.attackKey();
      else controller.skills.cast(cast.skillId, toWorldAim(cast.aim));
    },
    previewAim(preview) {
      if (preview === null || preview.cancel) {
        aimLayer.show(null);
        return;
      }
      aimLayer.show(previewGeometry(skillDisplayOf(preview.skillId), position, toWorldAim({ kind: "drag", ...preview })));
    },
    skillUi: () => controller.skills.ui(),
    unitCount: () => entities.visibleCount(),
    setZonesVisible: (v) => scene.setZonesVisible(v),
    corrections: () => controller.corrections(),
    destroy() {
      unbind();
      aimLayer.destroy();
      controller.destroy();
      scene.app.ticker.remove(frame);
      scene.destroy();
    },
  };
}
