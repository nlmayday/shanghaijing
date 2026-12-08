// 开发构建的预览参数：#/world?spawn=184,150 把模拟世界里自己的出生点挪到这个位置（米），截图看远处地标用。
// 只在开发构建里被调用（WorldPage 用 __SHJ_DEV_PAGES__ 守着）。
import type { BakedMap } from "./predict/bake-types";

const MM_PER_M = 1000;

export function withDevSpawn(bake: BakedMap, hash: string): BakedMap {
  const raw = new URLSearchParams(hash.split("?")[1] ?? "").get("spawn");
  if (raw === null) return bake;
  const parts = raw.split(",").map(Number);
  const [x, y] = parts;
  if (parts.length !== 2 || x === undefined || y === undefined || !Number.isFinite(x) || !Number.isFinite(y)) return bake;
  const xMm = Math.round(x * MM_PER_M);
  const yMm = Math.round(y * MM_PER_M);
  if (xMm < 0 || yMm < 0 || xMm > bake.widthMm || yMm > bake.heightMm) return bake;
  const first = bake.spawnPoints[0] ?? { id: "dev_spawn", xMm, yMm };
  return { ...bake, spawnPoints: [{ ...first, xMm, yMm }, ...bake.spawnPoints.slice(1)] };
}
