// 路由解析：纯函数。三类入口——首屏（静态打包）、世界模块与系统面板（懒加载），另有只在开发构建里出现的开发页。

export const PANEL_IDS = ["demo", "credits"] as const;
export type PanelId = (typeof PANEL_IDS)[number];

export const DEV_PAGE_IDS = ["gallery", "fx", "screens", "sprites"] as const;
export type DevPageId = (typeof DEV_PAGE_IDS)[number];

export type Route =
  | { readonly kind: "home" }
  | { readonly kind: "world" }
  | { readonly kind: "panel"; readonly panelId: PanelId }
  | { readonly kind: "dev"; readonly pageId: DevPageId }
  | { readonly kind: "not-found" };

const NOT_FOUND: Route = { kind: "not-found" };

function isOneOf<T extends string>(list: readonly T[], value: string | undefined): value is T {
  return value !== undefined && (list as readonly string[]).includes(value);
}

export function resolveRoute(hash: string, devPages: boolean): Route {
  const path = hash.replace(/^#/u, "").split("?")[0] ?? "";
  const parts = path.split("/").filter((p) => p.length > 0);
  const [head, id, ...rest] = parts;
  if (head === undefined) return { kind: "home" };
  if (head === "world" && id === undefined) return { kind: "world" };
  if (head === "panel" && rest.length === 0 && isOneOf(PANEL_IDS, id)) return { kind: "panel", panelId: id };
  if (head === "dev" && devPages && rest.length === 0 && isOneOf(DEV_PAGE_IDS, id)) return { kind: "dev", pageId: id };
  return NOT_FOUND;
}
