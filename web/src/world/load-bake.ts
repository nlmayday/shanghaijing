// 读烘焙产物 map.bake.json（data/maps/README.md §4）。同一份文件服务端也读；构建时由 vite 插件放到 maps/<id>/。
import { baseMapId } from "../state/world/map-id";
import { parseBakedMap } from "./predict";
import type { BakedMap } from "./predict";

// 试验场实例（地图 ID 带 #rN 后缀）与原图共用一份烘焙文件。
export { baseMapId };

export const bakeUrl = (mapId: string): string => `maps/${baseMapId(mapId)}/map.bake.json`;

export async function loadBake(mapId: string, fetchFn: typeof fetch = fetch): Promise<BakedMap> {
  const res = await fetchFn(bakeUrl(mapId), { cache: "no-cache" });
  if (!res.ok) throw new Error(`bake http ${res.status}`);
  const baked = parseBakedMap(await res.json());
  if (baked.mapId !== baseMapId(mapId)) throw new Error(`bake map_id ${baked.mapId} is not ${mapId}`);
  return baked;
}
