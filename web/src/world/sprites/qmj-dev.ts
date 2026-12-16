// 开发预览：青冥男弟子八方向待机与行走/跑步序列帧（DEC-173 动画试点，开发构建与开发机部署里 #/world?sprite=qmj 打开，&sheet=3d 换 3D 渲染图集）。
// 图集是美术线的工作稿，不进素材包、不进 git：本机放在 web/public/packs/_wip/qmj/（packs/ 整个被忽略），图集旁放同名帧表 json
// （docs/architecture/assets.md §4）。格子、锚点、比例、动作列、步距都从帧表读，与正式序列帧资源走同一条加载路径；正式资源到位后预览退场。
import type { AssetLoader, AssetResult } from "../../assets/loader";
import { rid, type ManifestEntry, type ResourceId } from "../../assets/manifest";
import type { LoadedSprite } from "./sprite-loader";

export const QMJ_DEV_ID: ResourceId = rid("CHR_QMJ_LOCOMOTION_SPRITE_V001");
export type QmjSheet = "codex" | "3d";
const TABLES: Readonly<Record<QmjSheet, string>> = {
  codex: "CHR_QMJ_LOCOMOTION_SPRITE_V001.json",
  "3d": "CHR_QMJ_3D_LOCOMOTION_SPRITE_V001.json",
};
const WIP_DIR = "_wip/qmj/";

/**
 * 预览参数：#/world? 后的（本机 mock）与页面地址 ? 后的（测试机：登录、选角后进 #/world 不带参数，search 一直保留）合起来，hash 里的优先。
 */
function query(hash: string, search: string): URLSearchParams {
  const merged = new URLSearchParams(search);
  new URLSearchParams(hash.split("?")[1] ?? "").forEach((v, k) => merged.set(k, v));
  return merged;
}

export function qmjRequested(hash: string, search = ""): boolean {
  return query(hash, search).get("sprite") === "qmj";
}

/** URL 里的 &sheet=：3d 选 3D 渲染图集，其余用 Codex 图集。 */
export function qmjSheet(hash: string, search = ""): QmjSheet {
  return query(hash, search).get("sheet") === "3d" ? "3d" : "codex";
}

/** 所选图集的帧表地址（相对资源包根地址）。 */
export function qmjTableUrl(sheet: QmjSheet, base: string): string {
  return `${base}${WIP_DIR}${TABLES[sheet]}`;
}

/** URL 里的 &stride=（米），覆盖帧表的步距；没给或不合法时 null（用帧表的）。 */
export function qmjStrideOverride(hash: string, search = ""): number | null {
  const raw = query(hash, search).get("stride");
  const v = raw === null ? Number.NaN : Number(raw);
  return Number.isFinite(v) && v > 0 ? v : null;
}

const ENTRY: ManifestEntry = { id: QMJ_DEV_ID, type: "sprite", file: `${WIP_DIR}${TABLES.codex}`, width: 224, height: 192, placeholder: false, license: "wip" };

/** 把预览图集接到精灵加载器前面：预览 ID 由 load 加载，其余照旧交给原加载器。 */
export function withDevSprite(base: AssetLoader<LoadedSprite>, load: () => Promise<LoadedSprite>): AssetLoader<LoadedSprite> {
  let result: AssetResult<LoadedSprite> = { status: "loading" };
  let pending: Promise<AssetResult<LoadedSprite>> | null = null;
  const listeners = new Set<(id: ResourceId) => void>();
  const start = (): Promise<AssetResult<LoadedSprite>> => {
    pending ??= load().then(
      (value): AssetResult<LoadedSprite> => ({ status: "ready", value, placeholder: false, entry: ENTRY }),
      (): AssetResult<LoadedSprite> => ({ status: "failed" }),
    ).then((r) => {
      result = r;
      listeners.forEach((l) => l(QMJ_DEV_ID));
      return r;
    });
    return pending;
  };
  return {
    get: (id) => (id === QMJ_DEV_ID ? start() : base.get(id)),
    peek(id) {
      if (id !== QMJ_DEV_ID) return base.peek(id);
      void start();
      return result;
    },
    subscribe(listener) {
      listeners.add(listener);
      const off = base.subscribe(listener);
      return () => {
        listeners.delete(listener);
        off();
      };
    },
  };
}
