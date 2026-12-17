// 资源清单（tools/placeholder 生成到 web/public/packs/manifest.json，格式见 tools/placeholder/README.md）。
// 资源 ID 格式：{域}_{对象}_{变体}_{资产类型}_V{三位版本}（03_content/13 §2）。

declare const resourceIdBrand: unique symbol;
/** 资源 ID。只能经 rid() 校验后得到，普通字符串与文件路径都不能直接当它用。 */
export type ResourceId = string & { readonly [resourceIdBrand]: true };

const ID_PATTERN = /^[A-Z][A-Z0-9]*(_[A-Z0-9]+){3,}_V\d{3}$/u;

export function isResourceId(value: string): value is ResourceId {
  return ID_PATTERN.test(value);
}

export function rid(value: string): ResourceId {
  if (!isResourceId(value)) throw new Error(`not a resource id: ${value}`);
  return value;
}

export interface ManifestEntry {
  readonly id: ResourceId;
  readonly type: string;
  /** 相对资源包根目录。 */
  readonly file: string;
  readonly width: number;
  readonly height: number;
  readonly placeholder: boolean;
  readonly license: string;
  /** 序列帧图集的帧表（相对资源包根目录；P2-D16，type atlas 时有，file 指图片）。 */
  readonly frames?: string;
  /** 地标图的摆放规格（assets.md §9，后端 23aa4de8）；没有时客户端退回 render-config。 */
  readonly fit?: ManifestFit;
}

/** 地标图的摆放规格：源图尺寸、脚底锚点、每米像素、接地阴影半轴（米）与可选透明度。 */
export interface ManifestFit {
  readonly srcSizePx: readonly number[];
  readonly anchorPx: readonly number[];
  readonly srcPxPerM: number;
  readonly shadowRadiiM: readonly number[];
  readonly shadowAlpha?: number;
}

export interface Manifest {
  readonly version: 1;
  /** 资源包的构建标识；与客户端构建时记下的不一致说明需要刷新。旧清单没有这个字段。 */
  readonly build: string | null;
  readonly entries: ReadonlyMap<ResourceId, ManifestEntry>;
}

const FIELDS = [
  ["id", "string"],
  ["type", "string"],
  ["file", "string"],
  ["width", "number"],
  ["height", "number"],
  ["placeholder", "boolean"],
  ["license", "string"],
] as const;

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

const pair = (v: unknown, positive: boolean): v is [number, number] =>
  Array.isArray(v) && v.length === 2 && v.every((n) => typeof n === "number" && Number.isFinite(n) && (positive ? n > 0 : n >= 0));

/** 校验 fit：两元数组、每米像素与阴影半轴为正、透明度在 0–1。 */
function parseFit(raw: unknown, index: number): ManifestFit {
  const bad = (): never => {
    throw new Error(`manifest entry ${index} has bad fit`);
  };
  if (!isRecord(raw)) return bad();
  const { srcSizePx, anchorPx, srcPxPerM, shadowRadiiM, shadowAlpha } = raw;
  if (!pair(srcSizePx, true) || !pair(anchorPx, false) || !pair(shadowRadiiM, true)) return bad();
  if (typeof srcPxPerM !== "number" || !(srcPxPerM > 0)) return bad();
  if (shadowAlpha !== undefined && (typeof shadowAlpha !== "number" || shadowAlpha < 0 || shadowAlpha > 1)) return bad();
  return { srcSizePx, anchorPx, srcPxPerM, shadowRadiiM, ...(shadowAlpha === undefined ? {} : { shadowAlpha }) };
}

function parseEntry(raw: unknown, index: number): ManifestEntry {
  if (!isRecord(raw)) throw new Error(`manifest entry ${index} is not an object`);
  for (const [field, kind] of FIELDS) {
    if (typeof raw[field] !== kind) throw new Error(`manifest entry ${index} missing ${field}`);
  }
  const id = raw["id"] as string;
  if (!isResourceId(id)) throw new Error(`manifest entry ${index} has bad id ${id}`);
  const frames = raw["frames"];
  if (frames !== undefined && typeof frames !== "string") throw new Error(`manifest entry ${index} has bad frames`);
  return {
    id,
    type: raw["type"] as string,
    file: raw["file"] as string,
    width: raw["width"] as number,
    height: raw["height"] as number,
    placeholder: raw["placeholder"] as boolean,
    license: raw["license"] as string,
    ...(frames === undefined ? {} : { frames }),
    ...(raw["fit"] === undefined ? {} : { fit: parseFit(raw["fit"], index) }),
  };
}

/** 校验并解析清单；不合格整份拒绝。 */
export function parseManifest(raw: unknown): Manifest {
  if (!isRecord(raw)) throw new Error("manifest is not an object");
  if (raw["version"] !== 1) throw new Error(`unsupported manifest version ${String(raw["version"])}`);
  if (!Array.isArray(raw["entries"])) throw new Error("manifest entries missing");
  const entries = new Map<ResourceId, ManifestEntry>();
  raw["entries"].forEach((e, i) => {
    const entry = parseEntry(e, i);
    if (entries.has(entry.id)) throw new Error(`duplicate resource id ${entry.id}`);
    entries.set(entry.id, entry);
  });
  const build = typeof raw["build"] === "string" ? raw["build"] : null;
  return { version: 1, build, entries };
}
