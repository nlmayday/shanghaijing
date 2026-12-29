// 读烘焙产物 map.bake.json（data/maps/README.md §4）。同一份文件服务端也读；构建时由 vite 插件放到 maps/<id>/。
import { parseBakedMap } from "./predict";
import type { BakedMap } from "./predict";

// 试验场实例的地图 ID 带 #rN 后缀（test_range#r3、按 w01 复制的 w01#r1，总指挥 2026-12-29）：与原图共用一份烘焙文件。
const INSTANCE_SUFFIX = /#r\d+$/u;

/** 去掉试验场实例后缀，得到烘焙文件对应的地图 ID；没有后缀的原样返回。 */
export const baseMapId = (mapId: string): string => mapId.replace(INSTANCE_SUFFIX, "");

export const bakeUrl = (mapId: string): string => `maps/${baseMapId(mapId)}/map.bake.json`;

export async function loadBake(mapId: string, fetchFn: typeof fetch = fetch): Promise<BakedMap> {
  const res = await fetchFn(bakeUrl(mapId), { cache: "no-cache" });
  if (!res.ok) throw new Error(`bake http ${res.status}`);
  const baked = parseBakedMap(await res.json());
  if (baked.mapId !== baseMapId(mapId)) throw new Error(`bake map_id ${baked.mapId} is not ${mapId}`);
  return baked;
}
