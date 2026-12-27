// 地图与传送的视图模型（P2-C10；04_ux/02 §4.6 UI-MAP-001/002/003；02_requirements/15 §11；02_requirements/24 §6；02_requirements/09 §7）。
// 全是服务端下发的视图：发现状态、风险、容量、传送费用与禁止状态都由服务端给，界面只过滤与显示，不算费用、不判发现。
// 地图视图合同落地后由它映射到这里。
import { mapText, tm } from "../../../i18n/map";
import type { WorldChart } from "./world-chart";
import type { HudMapMark, HudMapShape } from "../hud/hud-types";

export const MAP_SCREEN = { world: "UI-MAP-001", region: "UI-MAP-002", teleport: "UI-MAP-003" } as const;

export const MAP_TABS = ["world", "region"] as const;
export type MapTab = (typeof MAP_TABS)[number];

/** 风险等级（与 tokens 的 --risk-* 同名）。 */
export const MAP_RISKS = ["safe", "field", "huang", "xuan", "di", "tian"] as const;
export type MapRisk = (typeof MAP_RISKS)[number];

/** 区域容量（世界专项 §6 的分线容量，服务端给档位）。 */
export type RegionLoad = "normal" | "busy" | "full";

export interface CampView {
  readonly campId: string;
  readonly nameKey: string;
  /** 已徒步到达过这个营地。 */
  readonly discovered: boolean;
  /** 界碑已激活（可作为常规传送目的地）。 */
  readonly waystoneActive: boolean;
  /** 传到这里的费用（灵石，服务端按目的地算好）；服务端没给为空。 */
  readonly costLingshi: number | null;
  /** 角色当前就在这个营地。 */
  readonly current: boolean;
}

export interface RegionView {
  readonly regionId: string;
  readonly discovered: boolean;
  /** 区域名的文案键；未发现时界面不显示它。 */
  readonly nameKey: string;
  /** 风险档；服务端视图没给为 null，不显示（总指挥 2026-12-27：没有数据来源前不放占位）。 */
  readonly risk: MapRisk | null;
  /** 区域关闭（维护、地图关闭迁移）。 */
  readonly closed: boolean;
  /** 容量档位；服务端没给为空（不显示人数）。 */
  readonly load: RegionLoad | null;
  readonly current: boolean;
  readonly camps: readonly CampView[];
}

export interface WorldMapView {
  readonly regions: readonly RegionView[];
  /** 水墨示意图（节点与驿路）；不给时只列区域卡片。 */
  readonly chart?: WorldChart;
  /** 区域没有营地时不写“还没有到达营地”（服务端视图只列已激活的界碑，主城本来没有界碑）。 */
  readonly hideEmptyCamps?: boolean;
}

/** 世界地图上实际显示的区域：未发现的只剩“未知”，不带名字与营地。 */
export type ShownRegion = { readonly known: false; readonly regionId: string } | { readonly known: true; readonly region: RegionView };

/** 常规传送的禁止状态（04_ux/02 UI-MAP-003 三档；02_requirements/24 §6.2 全表），由服务端给出。 */
export const TELEPORT_BLOCKS = ["undiscovered", "combat", "pk_limited", "cave", "evacuating", "pending_loot", "event", "escort", "trade", "map_closing", "not_open"] as const;
export type TeleportBlock = (typeof TELEPORT_BLOCKS)[number];

export interface TeleportOffer {
  readonly campId: string;
  readonly destNameKey: string;
  /** 费用（灵石）：只来自服务端视图，客户端不按倍率重算。 */
  readonly costLingshi: number;
  readonly risk: MapRisk;
  /** 目的地已发现且界碑已激活。 */
  readonly discovered: boolean;
}

/** 传送命令的状态（调用方按服务端结果给出）。 */
export type MapCommand =
  | { readonly state: "idle" | "pending" | "querying" | "success" }
  | { readonly state: "error"; readonly errorText: string };

/** 服务端视图里可能出现的区域地点；只有 SHOWN_POINT_KINDS 会画出来。 */
export const REGION_POINT_KINDS = ["camp", "waystone", "exit", "respawn", "quest", "enemy_player", "rare_monster", "hidden_resource"] as const;
export type RegionPointKind = (typeof REGION_POINT_KINDS)[number];

/** 区域地图显示的地点（白名单）：敌对玩家、稀有怪、隐蔽资源一律不画（02_requirements/15 §11）。 */
export const SHOWN_POINT_KINDS = ["exit", "respawn", "quest", "camp", "waystone"] as const satisfies readonly RegionPointKind[];
export type ShownPointKind = (typeof SHOWN_POINT_KINDS)[number];

export interface RegionPoint {
  readonly pointId: string;
  readonly kind: RegionPointKind;
  readonly x: number;
  readonly y: number;
  readonly labelKey: string;
  /** 区域出口通往的地图 ID（传送门表）；不知道时不给，显示通用的“区域出口”。 */
  readonly destMapId?: string;
  /** 界碑看得见但本人还没激活（服务端按观察者给的激活状态）。 */
  readonly inactive?: boolean;
}

/** 地点显示名：出口有目的地时写“通往 某地”（未开放的加注），其余按文案键取。 */
export function pointLabel(p: RegionPoint): string {
  if (p.kind === "waystone" && p.inactive === true) return tm("loc.ui.map.site.waystone_inactive", { name: mapText(p.labelKey) });
  if (p.kind !== "exit" || p.destMapId === undefined) return mapText(p.labelKey);
  const name = mapText(`loc.world.map.${p.destMapId}`);
  return tm(p.labelKey === "loc.ui.map.site.exit_closed" ? "loc.ui.map.site.exit_to_closed" : "loc.ui.map.site.exit_to", { name });
}

export type ShownPoint = RegionPoint & { readonly kind: ShownPointKind };

export interface RegionMapView {
  readonly regionId: string;
  readonly nameKey: string;
  readonly risk: MapRisk | null;
  readonly shape: HudMapShape;
  readonly self: { readonly x: number; readonly y: number };
  readonly facingMdeg: number;
  readonly points: readonly RegionPoint[];
  /** 本图妖王的刷新状态（P2-C15，服务端 RegionBossWindow）；只有状态与时间窗，没有位置。不给不显示。 */
  readonly bosses?: readonly RegionBossRow[];
}

export interface RegionBossRow {
  readonly poolId: string;
  readonly nameKey: string;
  readonly state: "alive" | "respawning";
  /** 等待刷新时下次出现的时间窗（Unix 毫秒）；存活时为 0。 */
  readonly opensAtMs: number;
  readonly closesAtMs: number;
}

const clock = (ms: number): string => {
  const d = new Date(ms);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
};

/** 妖王状态文案：存活写“已现身”；等待刷新时写时间窗（本地时:分），时间窗已开还没刷出写“即将现身”。 */
export function bossStatusText(row: RegionBossRow, nowMs: number): string {
  if (row.state === "alive") return tm("loc.ui.map.boss.alive");
  if (nowMs >= row.opensAtMs) return tm("loc.ui.map.boss.soon");
  return tm("loc.ui.map.boss.window", { from: clock(row.opensAtMs), to: clock(row.closesAtMs) });
}

/** 世界地图上显示什么：未发现的区域只剩“未知”（不带名字与营地）；已发现的区域只带已到达的营地。 */
export function shownRegions(view: WorldMapView): readonly ShownRegion[] {
  return view.regions.map((r): ShownRegion => (r.discovered ? { known: true, region: { ...r, camps: r.camps.filter((c) => c.discovered) } } : { known: false, regionId: r.regionId }));
}

const isShown = (p: RegionPoint): p is ShownPoint => (SHOWN_POINT_KINDS as readonly string[]).includes(p.kind);

/** 区域地图的白名单过滤：视图里即使带了敌对玩家、稀有怪、隐蔽资源也不画。 */
export function shownPoints(points: readonly RegionPoint[]): readonly ShownPoint[] {
  return points.filter(isShown);
}

export function marksOf(points: readonly ShownPoint[]): readonly HudMapMark[] {
  return points.map((p) => ({ x: p.x, y: p.y, kind: p.kind }));
}

/** 区域地图上的标记：出口在图上写“通往 某地”（营地名在右栏，不在图上重复，免得和营地边的出口名叠字）。 */
export function labelledMarksOf(points: readonly ShownPoint[]): readonly HudMapMark[] {
  return points.map((p) => (p.kind === "exit" ? { x: p.x, y: p.y, kind: p.kind, label: pointLabel(p) } : { x: p.x, y: p.y, kind: p.kind }));
}

/** 目的地未发现先报“未发现”（目的地自己的状态），否则用服务端给的禁止状态。 */
export function teleportBlockOf(offer: TeleportOffer, block: TeleportBlock | null): TeleportBlock | null {
  return offer.discovered ? block : "undiscovered";
}

/** 世界地图上的传送入口：界碑已激活、不是当前营地、服务端给了费用才有；费用原样取视图。 */
export function offerOf(region: RegionView, camp: CampView): TeleportOffer | null {
  if (camp.current || !camp.waystoneActive || camp.costLingshi === null || region.risk === null) return null;
  return { campId: camp.campId, destNameKey: camp.nameKey, costLingshi: camp.costLingshi, risk: region.risk, discovered: camp.discovered };
}
