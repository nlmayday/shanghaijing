import "../../i18n/gallery-copy";
import { useMemo, useState, type ReactElement } from "react";
import { lookupCopy, t } from "../../i18n";
import { createAccountStore, type AccountClient, type RosterState } from "../../state/account";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { Icon, ItemSlot, Window, WindowStack } from "../../ui";
import { LoginScreen } from "../account/LoginScreen";
import Hud from "../panels/hud/Hud";
import { EMPTY_SKILL_BAR, NO_SKILL_TIP, type HudSkill, type HudSkillBar } from "../panels/hud/skill-types";
import type { HudView } from "../panels/hud/hud-types";
import { CreateCharacterScreen } from "../panels/roster/CreateCharacterScreen";
import { RosterScreen } from "../panels/roster/RosterScreen";
import { character } from "../panels/roster/test-helpers";
import { SAMPLE_MAP, SAMPLE_MAP_MARKS, SAMPLE_READY_VIEW } from "./gallery-hud-samples";
import { MapWindow } from "../panels/map/MapWindow";
import { TeleportConfirm } from "../panels/map/TeleportConfirm";
import type { HudRecall } from "../panels/hud/hud-types";
import { worldChartOf } from "../panels/map/world-chart";
import { mapSampleProps, SAMPLE_RECALL_NOW, SAMPLE_RECALLS, teleportSampleProps } from "./gallery-map-samples";
import { BAG_FULLER, CHARACTER, SAMPLE_BAG_OPS } from "./gallery-panel-samples";
import { windowOrigin, type WindowId } from "../panels/window-layout";
import { BagWindow } from "../panels/bag/BagWindow";
import { CharacterWindow } from "../panels/character/CharacterWindow";
import { WarehouseWindow } from "../panels/warehouse/WarehouseWindow";
import { ACCOUNT_WAREHOUSE, CHARACTER_WAREHOUSE, WAREHOUSE_BAG } from "./gallery-warehouse-samples";
import type { WarehouseKind } from "../panels/warehouse/warehouse-model";
import { RealmWindow } from "../panels/realm/RealmWindow";
import { FULL_REALM, SAMPLE_ARTS, SAMPLE_NOW_MS, SAMPLE_REALM } from "./gallery-realm-samples";
import { ShopWindow } from "../panels/shop/ShopWindow";
import { shopSampleProps } from "./gallery-shop-samples";
import { QuestWindow } from "../panels/quest/QuestWindow";
import { questSampleProps, SAMPLE_TRACKER_PROPS } from "./gallery-quest-samples";
import { TutorialOverlay } from "../panels/tutorial/TutorialOverlay";
import { hudWhitelist, type TutorialView } from "../panels/tutorial/tutorial-model";
import { newRoleHudView, sampleProjectMarker, sampleTutorialView } from "./gallery-tutorial-samples";
import { SettingsWindow } from "../panels/settings/SettingsWindow";
import { SETTINGS_TABS, type SettingsTab } from "../panels/settings/settings-model";
import { RoleDeleteDialog } from "../panels/roster/RoleDeleteDialog";
import { QUOTA_VIEW, RECYCLE_SAMPLE_ROSTER, recycleLifecycle, roleDeleteSampleProps, settingsSampleProps } from "./gallery-settings-samples";
import { sampleLootFor } from "./gallery-loot-samples";
import { stagingSample } from "./gallery-staging-samples";
import "./gallery.css";

// 整屏预览（只在开发构建里有路由）：#/dev/screens?s=login|register|roster|create|hud；s=hud&loot=near|full|taken 拾取列表（P2-C13）；s=roster&del=recycle|confirm|quota 删除与回收期（P2-C11）；s=hud&tutorial=1[&step=n] 叠新手引导（P2-C09）。
// 用写死的示例数据把一个界面铺满视口，给视觉打磨与截图验收用；不连服务器。

const SCREENS = ["login", "register", "roster", "create", "hud"] as const;
type ScreenId = (typeof SCREENS)[number];

const noop = (): void => undefined;
const never = (): Promise<never> => new Promise<never>(() => undefined);
const telemetry = createBufferedTelemetry();
const SAMPLE_LOGIN_MS = Date.UTC(2026, 10, 29, 12, 0);

/** s=hud&win=1：HUD 上叠一个可拖动的窗口式面板（P1-C19 截图验收用）；win=panels：叠背包与角色总览外壳（P2 骨架）；win=warehouse：叠角色仓库外壳（P2-C05）；win=realm：叠境界与功法外壳（P2-C06）；win=shop：叠商店外壳（P2-C07）；win=quest：叠任务窗口外壳（P2-C08）；win=map[&tab=region]：叠地图窗口外壳，win=teleport：叠传送确认框（P2-C10）；recall=channel|interrupted|cooldown|resumed：回城读条（P2-C10）；win=settings[&tab=…]：叠设置窗口外壳（P2-C11）。HUD 都带任务追踪示例。 */
function windowParam(hash: string): string | null {
  return new URLSearchParams(hash.split("?")[1] ?? "").get("win");
}

/** 窗口层与 HUD 同一套单位缩放（data-viewport="hud-pc"）；默认落点取 window-layout（避开常驻 HUD）。 */
function PreviewPanels(): ReactElement {
  // &staging=1|full：背包窗口里带奖励暂存区（full 为背包已满，领取禁用）。
  const stagingParam = new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("staging");
  const view = { width: window.innerWidth, height: window.innerHeight };
  const at = (id: WindowId): { x: number; y: number } => windowOrigin(id, view);
  return (
    <div data-viewport="hud-pc">
      <WindowStack>
        <CharacterWindow phase="ready" character={CHARACTER} initial={at("character")} onClose={noop} />
        <BagWindow phase="ready" bag={BAG_FULLER} lingshi={168n} initial={at("bag")} onClose={noop} onGoWarehouse={noop} onGoSell={noop} ops={SAMPLE_BAG_OPS} staging={stagingParam === null ? undefined : stagingSample(stagingParam === "full")} />
      </WindowStack>
    </div>
  );
}

/** win=warehouse：HUD 上叠仓库外壳（P2-C05），落在默认位置（目标框下方、技能栏上方居中）；标签页可切到账号仓库（&kind=account 直接打开账号仓库）。 */
function PreviewWarehouse(): ReactElement {
  const at = windowOrigin("warehouse", { width: window.innerWidth, height: window.innerHeight });
  const [kind, setKind] = useState<WarehouseKind>(() => (new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("kind") === "account" ? "account" : "character"));
  return (
    <div data-viewport="hud-pc">
      <WindowStack>
        <WarehouseWindow
          kind={kind}
          phase="ready"
          warehouse={kind === "account" ? ACCOUNT_WAREHOUSE : CHARACTER_WAREHOUSE}
          bag={WAREHOUSE_BAG}
          conflict={false}
          closedReason={null}
          initial={at}
          onClose={noop}
          onStore={noop}
          onTake={noop}
          onSort={noop}
          onKindChange={setKind}
        />
      </WindowStack>
    </div>
  );
}

/** win=realm：HUD 上叠境界与功法外壳（P2-C06），落在默认位置（与角色窗口同一落点）。 */
function PreviewRealm(): ReactElement {
  const at = windowOrigin("realm", { width: window.innerWidth, height: window.innerHeight });
  return (
    <div data-viewport="hud-pc">
      <WindowStack>
        <RealmWindow phase="ready" initialTab="realm" realm={cultFull(window.location.hash) ? FULL_REALM : SAMPLE_REALM} arts={SAMPLE_ARTS} nodeUp={null} nowMs={SAMPLE_NOW_MS} inCombat={false} outsideSafeZone={false} initial={at} onClose={noop} onBreakthrough={noop} onDismissNodeUp={noop} onConfirmSwitch={noop} onDecision={noop} onDraftLoadout={noop} onSubmitLoadout={noop} />
      </WindowStack>
    </div>
  );
}

/** win=shop：HUD 上叠商店外壳（P2-C07），落在默认位置（与仓库一样水平居中）；&tab=sell|buyback 直接打开出售或回购页。 */
function PreviewShop(): ReactElement {
  const at = windowOrigin("shop", { width: window.innerWidth, height: window.innerHeight });
  const tab = new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("tab");
  return (
    <div data-viewport="hud-pc">
      <WindowStack>
        <ShopWindow {...shopSampleProps(tab === "sell" || tab === "buyback" ? tab : "buy")} bag={WAREHOUSE_BAG} initial={at} />
      </WindowStack>
    </div>
  );
}

/** win=quest：HUD 上叠任务窗口外壳（P2-C08），落在默认位置（任务追踪右边），打开时选中主线示例。 */
function PreviewQuest(): ReactElement {
  const at = windowOrigin("quest", { width: window.innerWidth, height: window.innerHeight });
  return (
    <div data-viewport="hud-pc">
      <WindowStack>
        <QuestWindow {...questSampleProps()} initial={at} />
      </WindowStack>
    </div>
  );
}

/** win=map：HUD 上叠地图窗口外壳（P2-C10），落在默认位置（水平居中）；&tab=region 直接打开区域地图；&chart=1 世界地图用示意图（带世界总览底图）。 */
function PreviewMap(): ReactElement {
  const at = windowOrigin("map", { width: window.innerWidth, height: window.innerHeight });
  const q = new URLSearchParams(window.location.hash.split("?")[1] ?? "");
  const base = mapSampleProps(q.get("tab") === "region" ? "region" : "world");
  const props = q.get("chart") === "1" ? { ...base, world: { ...base.world, chart: worldChartOf("w01", ["town01", "w02"]) } } : base;
  return (
    <div data-viewport="hud-pc">
      <WindowStack>
        <MapWindow {...props} initial={at} />
      </WindowStack>
    </div>
  );
}

/** win=teleport：HUD 上叠传送确认框（P2-C10，UI-MAP-003；从山海城驿站界碑打开的示例）。 */
function PreviewTeleport(): ReactElement {
  return (
    <div data-viewport="hud-pc">
      <TeleportConfirm {...teleportSampleProps(false)} />
    </div>
  );
}

/** win=settings：HUD 上叠设置窗口外壳（P2-C11），落在默认位置（水平居中）；&tab=audio|controls|camera|help 直接打开那一栏。 */
function PreviewSettings(): ReactElement {
  const at = windowOrigin("settings", { width: window.innerWidth, height: window.innerHeight });
  const tab = new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("tab");
  const initial: SettingsTab = SETTINGS_TABS.find((x) => x === tab) ?? "graphics";
  const props = useMemo(() => settingsSampleProps(initial), [initial]);
  return (
    <div data-viewport="hud-pc">
      <WindowStack>
        <SettingsWindow {...props} initial={at} />
      </WindowStack>
    </div>
  );
}

/** s=roster&del=recycle|confirm|quota：选角屏带删除入口与回收期角色（P2-C11，UI-ROLE-003）；confirm、quota 再叠删除确认框（quota 为达到删除次数上限）。 */
function PreviewRosterDelete({ mode }: { readonly mode: "recycle" | "confirm" | "quota" }): ReactElement {
  return (
    <>
      <RosterScreen roster={RECYCLE_SAMPLE_ROSTER} selectingId={null} enterFailure={null} onEnter={noop} onCreate={noop} onRetry={noop} onLogout={noop} lifecycle={recycleLifecycle()} />
      {mode === "recycle" ? null : <RoleDeleteDialog {...roleDeleteSampleProps(false)} {...(mode === "quota" ? { view: QUOTA_VIEW } : {})} />}
    </>
  );
}

function deleteParam(hash: string): "recycle" | "confirm" | "quota" | null {
  const d = new URLSearchParams(hash.split("?")[1] ?? "").get("del");
  return d === "recycle" || d === "confirm" || d === "quota" ? d : null;
}

/** recall=channel|interrupted|cooldown|resumed：HUD 技能栏上方显示回城读条（P2-C10，UI-HUD-007 回城部分）。 */
function recallParam(hash: string): HudRecall | null {
  const r = new URLSearchParams(hash.split("?")[1] ?? "").get("recall");
  return r === "channel" || r === "interrupted" || r === "cooldown" || r === "resumed" ? SAMPLE_RECALLS[r] : null;
}

/** loot=near|full|taken：HUD 右下显示拾取列表（P2-C13，UI-HUD-004）：靠近掉落（一条在途、一件高价值即将消失、一件他人保护中）、背包满、被别人先拾取。 */
function lootParam(hash: string): { readonly view: NonNullable<ReturnType<typeof sampleLootFor>>; readonly onPick: () => void; readonly onPickAll: () => void } | null {
  const view = sampleLootFor(new URLSearchParams(hash.split("?")[1] ?? "").get("loot") ?? "", SAMPLE_RECALL_NOW);
  return view === null ? null : { view, onPick: noop, onPickAll: noop };
}

/** tutorial=1：HUD 上叠新手引导（P2-C09），&step=n 取第 n 步（1–5 强制教学，6–8 可跳过教学），默认第一步。 */
function tutorialParam(hash: string): TutorialView | null {
  const params = new URLSearchParams(hash.split("?")[1] ?? "");
  if (params.get("tutorial") !== "1") return null;
  return sampleTutorialView(Number(params.get("step") ?? "1") || 1);
}

function PreviewTutorial({ view }: { readonly view: TutorialView }): ReactElement {
  return <TutorialOverlay view={view} projectMarker={sampleProjectMarker} onFlowProgressed={noop} onSkipForced={noop} onSkipOptional={noop} />;
}

function PreviewWindow(): ReactElement {
  const item = { name: t("loc.ui.gallery.sample.sword"), quality: "bao" as const };
  return (
    <WindowStack>
      <Window title={t("loc.ui.gallery.sample.bag")} view="ready" initial={{ x: 240, y: 180 }} widthU={260} onClose={noop}>
        <span className="gallery-row">
          <ItemSlot view="ready" item={item} slotId="0" onMoveItem={noop} />
          <ItemSlot view="ready" item={{ ...item, quality: "xian" }} slotId="1" onMoveItem={noop} />
          <ItemSlot view="empty" slotId="2" onMoveItem={noop} />
          <ItemSlot view="empty" slotId="3" onMoveItem={noop} />
        </span>
      </Window>
    </WindowStack>
  );
}

function screenOf(hash: string): ScreenId {
  const s = new URLSearchParams(hash.split("?")[1] ?? "").get("s");
  return (SCREENS as readonly string[]).includes(s ?? "") ? (s as ScreenId) : "login";
}

function previewStore() {
  // 注册预览要显示协议行：给一份与开发服同形的占位协议（版本 1，正文键 loc.agreement.v1.body）。
  const registrationAgreement = async () => ({ ok: true, value: { agreementVersion: 1, documentKey: "loc.agreement.v1.body" } });
  // 区服与公告（P2-B18）：与开发机配置同样的一个区服、一条欢迎公告。
  const listServers = async () => ({ ok: true, value: { servers: [{ serverId: "server_qingqiu", nameKey: "loc.server.qingqiu.name", status: 4, recommended: true, characterCount: 0 }], characterCountsIncluded: false } });
  const listAnnouncements = async () => ({
    ok: true,
    value: { announcements: [{ announcementId: "notice_p2_welcome", titleKey: "loc.notice.p2_welcome.title", title: "", bodyKey: "loc.notice.p2_welcome.body", body: "", publishedAtUnixMs: BigInt(Date.UTC(2026, 11, 25)), priority: 100, expiresAtUnixMs: 0n }] },
  });
  const client = { register: never, login: never, registrationAgreement, listServers, listAnnouncements } as unknown as AccountClient;
  const memory = new Map<string, string>();
  const storage = { getItem: (k: string) => memory.get(k) ?? null, setItem: (k: string, v: string) => void memory.set(k, v), removeItem: (k: string) => void memory.delete(k) };
  return createAccountStore({ client, now: () => 0, storage, newRequestId: () => "preview" });
}

const ROSTER: RosterState = {
  status: "ready",
  slotCount: 4,
  openClassIds: ["qmj"],
  characters: [
    character({ id: "c1", name: t("loc.ui.gallery.sample.role_a"), login: SAMPLE_LOGIN_MS }),
    character({ id: "c2", name: t("loc.ui.gallery.sample.role_b"), node: 2, login: SAMPLE_LOGIN_MS }),
  ],
};

const key = (skillId: string, slot: HudSkill["slot"], over: Partial<HudSkill> = {}): HudSkill => ({
  tip: NO_SKILL_TIP,
  skillId,
  slot,
  name: lookupCopy(`loc.skill.${skillId}.name`),
  aimKind: "direction",
  shape: { kind: "sector", radiusM: 2.5, angleDeg: 90 },
  rangeM: 2.5,
  unlocked: true,
  cooldownLeftMs: 0,
  cooldownTotalMs: 5000,
  resourceShort: false,
  noTarget: false,
  outOfRange: false, offensive: true,
  baseCooldownMs: 5000,
  ...over,
});

/** P1 节点 1：普攻加两个门派技能（一个冷却中），第三个门派位锁定。 */
const P1_BAR: HudSkillBar = {
  ...EMPTY_SKILL_BAR,
  skills: [
    key("qmj_a0", "basic", { aimKind: "target", shape: { kind: "single" }, cooldownTotalMs: 0 }),
    key("qmj_a1", "s1", { cooldownLeftMs: 2300 }),
    key("qmj_a2", "s2", { shape: { kind: "dash", lengthM: 6 } }),
  ],
};
const HUD_VIEW: HudView = { ...SAMPLE_READY_VIEW, skillBar: P1_BAR };

/** boss=1：附近有战斗中的区域首领（P2-C15 首领条验收图，目标框保持原样例，表明首领条与选中目标无关）：第 2/3 阶段、正在施放、本人贡献未达门槛；boss=eligible 时已达标。 */
function bossParam(hash: string, view: HudView): HudView {
  const mode = new URLSearchParams(hash.split("?")[1] ?? "").get("boss");
  if (mode === null) return view;
  const eligible = mode === "eligible";
  return {
    ...view,
    bossBar: {
      id: "90",
      name: "",
      templateId: "m108",
      hp: 6200,
      hpMax: 10000,
      boss: { phaseIndex: 2, phaseCount: 3, thresholdsBps: [7000, 3500], castingSkillId: "qmj_a1", contribution: { bps: eligible ? 460 : 180, thresholdBps: 300, eligible } },
    },
  };
}

function Screen({ id }: { readonly id: ScreenId }): ReactElement {
  const store = useMemo(previewStore, []);
  switch (id) {
    case "login":
    case "register":
      return <LoginScreen store={store} telemetry={telemetry} now={() => 0} initialMode={id} />;
    case "roster": {
      const del = deleteParam(window.location.hash);
      if (del !== null) return <PreviewRosterDelete mode={del} />;
      return <RosterScreen roster={ROSTER} selectingId={null} enterFailure={null} onEnter={noop} onCreate={noop} onRetry={noop} onLogout={noop} />;
    }
    case "create":
      return <CreateCharacterScreen openClassIds={["qmj"]} pending={false} error={null} onSubmit={noop} onBack={noop} />;
    case "hud":
      return <HudScreen />;
  }
}

/** recast=open|ended|controlled：二段释放技能（乘风返影）放在第三个门派位的三种键面（P2-C12 验收图）：窗口开着（倒计时 3 秒）、
 * 窗口结束转冷却（20 秒）、窗口开着时被眩晕（键禁用，倒计时照常）。 */
function recastParam(hash: string, view: HudView): HudView {
  const mode = new URLSearchParams(hash.split("?")[1] ?? "").get("recast");
  if (mode !== "open" && mode !== "ended" && mode !== "controlled") return view;
  const windowOpen = { recastLeftMs: 2300, recastTotalMs: 4000 };
  const ended = { cooldownLeftMs: 19_400, cooldownTotalMs: 20_000 };
  const f2 = key("wly_f2", "s3", { aimKind: "self", shape: { kind: "single" }, baseCooldownMs: 20_000, cooldownTotalMs: 20_000, ...(mode === "ended" ? ended : windowOpen) });
  const skillBar = { ...view.skillBar, skills: [...view.skillBar.skills.filter((k) => k.slot !== "s3"), f2] };
  const control = mode === "controlled" ? { statusId: "stun", kind: "hard" as const, remainingMs: 1200 } : view.control;
  return { ...view, skillBar, ...(control === undefined ? {} : { control }) };
}

const cultFull = (hash: string): boolean => new URLSearchParams(hash.split("?")[1] ?? "").get("cult") === "full";

/** cult=full：境界边界节点（炼气圆满，与境界窗口的 FULL_REALM 同一组数）修为已满，修为条右端写“已满”、悬停提示需突破（P2-B09c 验收图）。 */
function cultivationParam(hash: string, view: HudView): HudView {
  if (!cultFull(hash) || view.self === null) return view;
  const { node, cultivation } = FULL_REALM;
  return { ...view, self: { ...view.self, realmNode: node }, exp: { current: cultivation.current, required: cultivation.needed, full: true } };
}

/** s=hud：HUD 加任务追踪示例；win= 叠窗口外壳；tutorial=1 叠新手引导；强制教学按这一步收起 HUD 元素（新角色，境界节点 1）。 */
function HudScreen(): ReactElement {
  const tutorial = tutorialParam(window.location.hash);
  const visible = tutorial !== null ? hudWhitelist(tutorial) : undefined;
  const view = recastParam(window.location.hash, bossParam(window.location.hash, cultivationParam(window.location.hash, visible !== undefined ? newRoleHudView(HUD_VIEW) : HUD_VIEW)));
  return (
    <div className="preview-world">
      <Hud read={() => view} map={SAMPLE_MAP} renderIcon={(i, label, fallback) => <Icon id={i} label={label} fallback={fallback} />} onCycleTarget={noop} onCast={noop} onAimPreview={noop} onRespawn={noop} onRetryNet={noop} onBackToLogin={noop} telemetry={telemetry} now={() => SAMPLE_RECALL_NOW} questTracker={SAMPLE_TRACKER_PROPS} mapMarks={SAMPLE_MAP_MARKS} recall={recallParam(window.location.hash)} loot={lootParam(window.location.hash)} onRecall={noop} {...(visible !== undefined ? { visibleElements: visible } : {})} />
      {tutorial !== null ? <PreviewTutorial view={tutorial} /> : null}
      {windowParam(window.location.hash) === "1" ? <PreviewWindow /> : null}
      {windowParam(window.location.hash) === "quest" ? <PreviewQuest /> : null}
      {windowParam(window.location.hash) === "panels" ? <PreviewPanels /> : null}
      {windowParam(window.location.hash) === "warehouse" ? <PreviewWarehouse /> : null}
      {windowParam(window.location.hash) === "realm" ? <PreviewRealm /> : null}
      {windowParam(window.location.hash) === "shop" ? <PreviewShop /> : null}
      {windowParam(window.location.hash) === "map" ? <PreviewMap /> : null}
      {windowParam(window.location.hash) === "teleport" ? <PreviewTeleport /> : null}
      {windowParam(window.location.hash) === "settings" ? <PreviewSettings /> : null}
    </div>
  );
}

export default function ScreenPreview(): ReactElement {
  return (
    <div className="preview" data-testid="screen-preview">
      <Screen id={screenOf(window.location.hash)} />
    </div>
  );
}
