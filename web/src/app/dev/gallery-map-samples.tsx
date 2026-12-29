import type { ReactNode } from "react";
import { th } from "../../i18n/hud";
import { tm } from "../../i18n/map";
import { RecallBar } from "../panels/hud/RecallBar";
import type { HudRecall } from "../panels/hud/hud-types";
import { MapWindow, type MapWindowProps } from "../panels/map/MapWindow";
import { TeleportConfirm, type TeleportConfirmProps } from "../panels/map/TeleportConfirm";
import { TeleportWindow, type TeleportWindowProps } from "../panels/map/TeleportWindow";
import type { TeleportRow } from "../panels/map/teleport-assets";
import { type CampView, type MapTab, type RegionMapView, type RegionView, type TeleportOffer, type WorldMapView } from "../panels/map/map-model";
import { SAMPLE_MAP, SAMPLE_READY_VIEW, SAMPLE_REGION_POINTS } from "./gallery-hud-samples";
import type { SampleState } from "./gallery-samples";

// P2-C10 样张：世界地图、区域地图（UI-MAP-001、UI-MAP-002）、传送确认（UI-MAP-003）、回城读条（UI-HUD-007 回城部分），各五种状态。
// 数据是写死的示例，不连服务端。示例角色（境界节点 3）在青丘外围：到过山海城，从东出口进过黑水泽但还没到泽畔寨，
// 其余区域未发现。视图里故意带了未发现区域的名字、敌对玩家与稀有怪，显示层要把它们过滤掉。费用是示例里的“服务端给的数”。

const noop = (): void => undefined;

const camp = (id: string, over: Partial<CampView> = {}): CampView => ({ campId: id, nameKey: `loc.ui.map.sample.camp.${id}`, discovered: true, waystoneActive: true, costLingshi: 50, current: false, ...over });
const region = (id: string, over: Partial<RegionView> = {}): RegionView => ({ regionId: id, discovered: true, nameKey: `loc.ui.map.sample.region.${id}`, risk: "field", closed: false, load: "normal", current: false, camps: [], ...over });

export const SAMPLE_WORLD: WorldMapView = {
  regions: [
    region("hub", { risk: "safe", load: "busy", camps: [camp("hub")] }),
    region("qq", { current: true, camps: [camp("qq", { current: true })] }),
    region("hs", { camps: [camp("hs", { discovered: false, waystoneActive: false, costLingshi: 71 })] }),
    region("cy", { discovered: false, camps: [camp("cy", { costLingshi: 100 })] }),
    region("cs", { discovered: false }),
    region("kl", { discovered: false }),
  ],
};

/** 区域地图：与 HUD 小地图同一张样张地图（青丘外围），自己的位置同 HUD 示例。 */
export const SAMPLE_REGION: RegionMapView = {
  regionId: "qq",
  // 样张地图不是真的 w01（尺寸不同），不垫手绘底图。
  mapId: "sample",
  nameKey: "loc.ui.map.sample.region.qq",
  risk: "field",
  shape: SAMPLE_MAP,
  self: SAMPLE_READY_VIEW.selfPos,
  facingMdeg: SAMPLE_READY_VIEW.selfFacingMdeg,
  points: SAMPLE_REGION_POINTS,
  // 妖王刷新窗口样例（P2-C15）：一只存活、一只等待刷新（时间窗按打开样张的时刻往后推）。
  bosses: [
    { poolId: "qq_fox", nameKey: "loc.monster.m108.name", state: "alive", opensAtMs: 0, closesAtMs: 0 },
    { poolId: "qq_fox_b", nameKey: "loc.monster.m108.name", state: "respawning", opensAtMs: Date.now() + 20 * 60_000, closesAtMs: Date.now() + 45 * 60_000 },
  ],
};

const HUB_OFFER: TeleportOffer = { campId: "hub", destNameKey: "loc.ui.map.sample.camp.hub", costLingshi: 50, risk: "safe", discovered: true };
const HS_OFFER: TeleportOffer = { campId: "hs", destNameKey: "loc.ui.map.sample.camp.hs", costLingshi: 71, risk: "field", discovered: false };

export const mapSampleProps = (tab: MapTab): MapWindowProps => ({
  phase: "ready",
  world: SAMPLE_WORLD,
  region: SAMPLE_REGION,
  teleportBlock: null,
  teleport: { state: "idle" },
  initialTab: tab,
  initial: { x: 0, y: 0 },
  onClose: noop,
  onTeleport: noop,
  onDecision: noop,
});

function mapSampleFor(tab: MapTab, state: SampleState): ReactNode {
  const base = { ...mapSampleProps(tab), inline: true };
  switch (state) {
    case "loading":
      return <MapWindow {...base} phase="loading" />;
    case "empty":
      return tab === "world" ? <MapWindow {...base} world={{ regions: [] }} /> : <MapWindow {...base} region={null} />;
    case "error":
      return <MapWindow {...base} phase="error" errorText={tm("loc.ui.map.sample.error")} onRetry={noop} />;
    case "disabled":
      return <MapWindow {...base} phase="disabled" disabledReason={tm("loc.ui.map.sample.disabled")} />;
    default:
      return <MapWindow {...base} />;
  }
}

export const mapSample = (state: SampleState): ReactNode => mapSampleFor("world", state);
export const mapRegionSample = (state: SampleState): ReactNode => mapSampleFor("region", state);

export const teleportSampleProps = (inline: boolean): TeleportConfirmProps => ({ offer: HUB_OFFER, block: null, command: { state: "idle" }, inline, onDecision: noop, onConfirm: noop, onCancel: noop });

export function teleportSample(state: SampleState): ReactNode {
  const base = teleportSampleProps(true);
  switch (state) {
    case "loading":
      return <TeleportConfirm {...base} command={{ state: "querying" }} />;
    case "empty":
      // 从泽畔寨的传送 NPC 列表点了还没到过的目的地：未发现，确认禁用并说明。
      return <TeleportConfirm {...base} offer={HS_OFFER} />;
    case "error":
      return <TeleportConfirm {...base} command={{ state: "error", errorText: tm("loc.ui.map.sample.failed") }} />;
    case "disabled":
      return <TeleportConfirm {...base} block="combat" />;
    default:
      return <TeleportConfirm {...base} />;
  }
}

/** 传送 NPC 的目的地列表（P2-C10）：山海城可去，泽畔寨未发现，赤炎关已发现但示例角色在战斗中。 */
const tpRow = (offer: TeleportOffer, block: TeleportRow["block"]): TeleportRow => ({ destinationId: offer.campId, cost: BigInt(offer.costLingshi), currencyId: "lingshi", block, offer });
const SAMPLE_TP_ROWS: readonly TeleportRow[] = [
  tpRow(HUB_OFFER, null),
  tpRow(HS_OFFER, "undiscovered"),
  tpRow({ campId: "cy", destNameKey: "loc.ui.map.sample.camp.cy", costLingshi: 100, risk: "huang", discovered: true }, "combat"),
];

const teleportListProps: TeleportWindowProps = {
  phase: "ready",
  rows: SAMPLE_TP_ROWS,
  selected: null,
  command: { state: "idle" },
  inline: true,
  initial: { x: 0, y: 0 },
  onPick: noop,
  onConfirm: noop,
  onCancelConfirm: noop,
  onDecision: noop,
  onRetry: noop,
  onClose: noop,
};

export function teleportListSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return <TeleportWindow {...teleportListProps} phase="loading" />;
    case "empty":
      return <TeleportWindow {...teleportListProps} rows={[]} />;
    case "error":
      return <TeleportWindow {...teleportListProps} phase="error" />;
    case "disabled":
      // 选了战斗中的目的地：确认框禁用并说明。
      return <TeleportWindow {...teleportListProps} selected="cy" />;
    default:
      return <TeleportWindow {...teleportListProps} />;
  }
}

/** 回城示例的“现在”：读条与冷却都按这个时刻与服务端给的绝对时间戳算。 */
export const SAMPLE_RECALL_NOW = 1_000_000;

export const SAMPLE_RECALLS = {
  channel: { state: "channeling", startedAtMs: SAMPLE_RECALL_NOW - 6200, endsAtMs: SAMPLE_RECALL_NOW + 3800 },
  interrupted: { state: "interrupted", reason: "damage", cooldownEndsAtMs: SAMPLE_RECALL_NOW + 28_000, resumed: false },
  cooldown: { state: "cooldown", cooldownEndsAtMs: SAMPLE_RECALL_NOW + 12_000 },
  resumed: { state: "arrived", resumed: true },
  querying: { state: "querying" },
} as const satisfies Readonly<Record<string, HudRecall>>;

const recallBar = (recall: HudRecall): ReactNode => (
  <div className="gallery-recall">
    <RecallBar recall={recall} now={() => SAMPLE_RECALL_NOW} />
  </div>
);

export function recallSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return recallBar(SAMPLE_RECALLS.querying);
    case "empty":
      return <small>{th("loc.ui.hud.recall.gallery_idle")}</small>;
    case "error":
      return recallBar(SAMPLE_RECALLS.interrupted);
    case "disabled":
      return recallBar(SAMPLE_RECALLS.cooldown);
    default:
      return (
        <span className="gallery-col">
          {recallBar(SAMPLE_RECALLS.channel)}
          {recallBar(SAMPLE_RECALLS.resumed)}
        </span>
      );
  }
}
