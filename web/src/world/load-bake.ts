// 读烘焙产物 map.bake.json（data/maps/README.md §4）。同一份文件服务端也读；构建时由 vite 插件放到 maps/<id>/。
import { parseBakedMap } from "./predict";
import type { BakedMap } from "./predict";

export const bakeUrl = (mapId: string): string => `maps/${mapId}/map.bake.json`;

export async function loadBake(mapId: string, fetchFn: typeof fetch = fetch): Promise<BakedMap> {
  const res = await fetchFn(bakeUrl(mapId), { cache: "no-cache" });
  if (!res.ok) throw new Error(`bake http ${res.status}`);
  const baked = parseBakedMap(await res.json());
  if (baked.mapId !== mapId) throw new Error(`bake map_id ${baked.mapId} is not ${mapId}`);
  return baked;
}
