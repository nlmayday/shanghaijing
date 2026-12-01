// 世界里的表现播放器装配（P1-F03）：门派表现键登记 + 默认表现回退 + 播放器。
import { qingmingLoaders } from "./content/qingming";
import { createDefaultFx } from "./default-fx";
import { createFxPlayer, type FxPlayer, type FxPlayReporter } from "./player";
import { createFxRegistry } from "./registry";

/** 新门派的表现模块在这里并入（各门派自己的分包，懒加载）。 */
const LOADERS = { ...qingmingLoaders };

export function createWorldFxPlayer(report: FxPlayReporter): FxPlayer {
  const fallback = createDefaultFx();
  return createFxPlayer(createFxRegistry(LOADERS, fallback, report), fallback, report);
}
