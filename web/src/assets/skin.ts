// 皮肤清单覆盖（docs/architecture/assets.md §6）：先读基础清单，配置了皮肤再读 skins/<皮肤名>/manifest.json 覆盖同 ID 的条目。
// 皮肤清单读不到或不合格时用基础清单，只上报，不卡住加载。
import { parseManifest, type Manifest, type ManifestEntry, type ResourceId } from "./manifest";
import type { PackConfig } from "./pack-config";

export const MANIFEST_FILE = "manifest.json";

/** 同 ID 的条目换成皮肤的（文件与帧表路径相对皮肤目录，换成相对资源包根）；基础清单没有的 ID 不加。构建标识用基础清单的。 */
export function applySkin(base: Manifest, skin: Manifest, skinDir: string): Manifest {
  const entries = new Map<ResourceId, ManifestEntry>(base.entries);
  skin.entries.forEach((e, id) => {
    const baseEntry = entries.get(id);
    if (baseEntry === undefined) return;
    // 皮肤条目不带 fit 时沿用基础条目的（同尺寸、同锚点，assets.md §9）。
    const fit = e.fit ?? baseEntry.fit;
    entries.set(id, { ...e, file: `${skinDir}${e.file}`, ...(e.frames === undefined ? {} : { frames: `${skinDir}${e.frames}` }), ...(fit === undefined ? {} : { fit }) });
  });
  return { ...base, entries };
}

export async function loadPackManifest(cfg: PackConfig, fetchJson: (url: string) => Promise<unknown>, warn: (detail: string) => void): Promise<Manifest> {
  const base = parseManifest(await fetchJson(`${cfg.base}${MANIFEST_FILE}`));
  if (cfg.skin === null) return base;
  const skinDir = `skins/${cfg.skin}/`;
  try {
    return applySkin(base, parseManifest(await fetchJson(`${cfg.base}${skinDir}${MANIFEST_FILE}`)), skinDir);
  } catch (err: unknown) {
    warn(`skin ${cfg.skin}: ${String(err)}`);
    return base;
  }
}
