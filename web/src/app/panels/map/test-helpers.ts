// 地图面板测试用的示例视图：文案键故意用不在文案表里的键，界面按“缺键显示键名”显示，测试直接对键名断言。
import type { HudMapShape } from "../hud/hud-types";
import type { CampView, RegionMapView, RegionView, TeleportOffer, WorldMapView } from "./map-model";

export function camp(campId: string, over: Partial<CampView> = {}): CampView {
  return { campId, nameKey: `test.camp.${campId}`, discovered: true, waystoneActive: true, costLingshi: 50, current: false, ...over };
}

export function region(regionId: string, over: Partial<RegionView> = {}): RegionView {
  return { regionId, discovered: true, nameKey: `test.region.${regionId}`, risk: "field", closed: false, load: "normal", current: false, camps: [], ...over };
}

/** 山海城与青丘已发现（青丘是当前区域）；黑水泽已发现但营地未到；赤炎未发现（视图里就算带了名字也不能显示）。 */
export const WORLD: WorldMapView = {
  regions: [
    region("hub", { risk: "safe", camps: [camp("hub_station", { costLingshi: 50 })] }),
    region("qq", { current: true, camps: [camp("qq_camp", { current: true })] }),
    region("hs", { camps: [camp("hs_camp", { discovered: false, waystoneActive: false, costLingshi: 71 })] }),
    region("cy", { discovered: false, camps: [camp("cy_camp", { costLingshi: 100 })] }),
  ],
};

export const SHAPE: HudMapShape = {
  widthM: 100,
  heightM: 80,
  safeZones: [{ kind: "circle", x: 20, y: 20, r: 10 }],
  spawnAreas: [],
  ground: { defaultMaterial: "grass", areas: [], paths: [] },
  blockers: [],
};

/** 区域地图：入口、复活点、任务目标、营地与界碑之外，还故意混进敌对玩家、未发现的稀有怪和隐蔽资源。 */
export const REGION: RegionMapView = {
  regionId: "qq",
  mapId: "test_map",
  nameKey: "test.region.qq",
  risk: "field",
  shape: SHAPE,
  self: { x: 30, y: 30 },
  facingMdeg: 0,
  points: [
    { pointId: "camp", kind: "camp", x: 20, y: 20, labelKey: "test.point.camp" },
    { pointId: "stone", kind: "waystone", x: 24, y: 18, labelKey: "test.point.stone" },
    { pointId: "exit", kind: "exit", x: 98, y: 40, labelKey: "test.point.exit" },
    { pointId: "respawn", kind: "respawn", x: 20, y: 22, labelKey: "test.point.respawn" },
    { pointId: "quest", kind: "quest", x: 70, y: 60, labelKey: "test.point.quest" },
    { pointId: "enemy", kind: "enemy_player", x: 50, y: 50, labelKey: "test.point.enemy" },
    { pointId: "rare", kind: "rare_monster", x: 60, y: 10, labelKey: "test.point.rare" },
    { pointId: "ore", kind: "hidden_resource", x: 80, y: 70, labelKey: "test.point.ore" },
  ],
};

export const OFFER: TeleportOffer = { campId: "hub_station", destNameKey: "test.camp.hub_station", costLingshi: 50, risk: "safe", discovered: true };
