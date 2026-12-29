// 开发预览 #/world?mock=1&map=<地图 ID>：模拟世界换成别的地图（美术接线截图用，只在开发构建的模拟源里）。
// 只认小写字母、数字与下划线，其余一律用默认图，不拼进地址的路径。
const MAP_ID = /^[a-z0-9_]+$/u;

export function mockMapIdFrom(hash: string, fallback: string): string {
  const id = new URLSearchParams(hash.split("?")[1] ?? "").get("map") ?? "";
  return MAP_ID.test(id) ? id : fallback;
}

const MM_PER_M = 1000;
const AT = /^(\d+(?:\.\d+)?),(\d+(?:\.\d+)?)$/u;

/** 开发预览 &at=x,y（米）：模拟世界里自己出生在这一点（截某个地点用）；不给或格式不对返回 null，用地图出生点。 */
export function mockSpawnFrom(hash: string): { readonly xMm: number; readonly yMm: number } | null {
  const m = AT.exec(new URLSearchParams(hash.split("?")[1] ?? "").get("at") ?? "");
  if (m === null) return null;
  return { xMm: Math.round(Number(m[1]) * MM_PER_M), yMm: Math.round(Number(m[2]) * MM_PER_M) };
}

/** 开发预览 &monsters=m103,m106：模拟世界按这些怪物模板轮流刷怪（美术接线截图用）；不合格的项丢掉，全不合格用默认。 */
export function mockTemplatesFrom(hash: string, fallback: readonly string[]): readonly string[] {
  const raw = new URLSearchParams(hash.split("?")[1] ?? "").get("monsters") ?? "";
  const ids = raw.split(",").filter((id) => MAP_ID.test(id));
  return ids.length > 0 ? ids : fallback;
}
