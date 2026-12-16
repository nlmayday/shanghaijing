// 资源包根地址与皮肤（docs/architecture/assets.md §5、§6）：运行时读 index.html 的 meta，部署时改它即可，不用重新构建。
//   <meta name="shj-pack-base" content="https://<桶域名>/shj/packs/">   默认同域 packs/
//   <meta name="shj-skin" content="<皮肤名>">                          不写就是不换皮；皮肤名只用小写字母、数字、-、_
export const DEFAULT_PACK_BASE = "packs/";

export interface PackConfig {
  /** 资源包根地址，以 / 结尾。 */
  readonly base: string;
  /** 皮肤名；null 表示用基础清单。 */
  readonly skin: string | null;
}

const ABSOLUTE = /^https?:\/\/[^/\s]+(\/[^\s]*)?$/iu;
const RELATIVE = /^(?![a-z][a-z0-9+.-]*:)(?!\/\/)[^\s]+$/iu;
const SKIN_NAME = /^[a-z0-9_-]+$/u;

function baseOf(raw: string | null): string {
  const v = raw?.trim() ?? "";
  if (v === "" || !(ABSOLUTE.test(v) || RELATIVE.test(v))) return DEFAULT_PACK_BASE;
  return v.endsWith("/") ? v : `${v}/`;
}

/** 从 meta 读配置；不合法的值退回默认。 */
export function packConfigFrom(readMeta: (name: string) => string | null): PackConfig {
  const skin = readMeta("shj-skin")?.trim() ?? "";
  return { base: baseOf(readMeta("shj-pack-base")), skin: SKIN_NAME.test(skin) ? skin : null };
}

let cached: PackConfig | null = null;

/** 浏览器里的配置（读一次）；没有 document 时（测试、worker）用默认。 */
export function packConfig(): PackConfig {
  cached ??= packConfigFrom((name) => (typeof document === "undefined" ? null : (document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content ?? null)));
  return cached;
}
