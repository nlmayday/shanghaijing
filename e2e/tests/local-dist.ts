// 用本机构建的客户端联调开发机（还没部署的前端改动先在本机验）：设了 SHJ_LOCAL_DIST（web 的 devhost 构建输出目录，
// 例如 web/dist）时，页面仍从开发机打开（同源，接口与 WebSocket 照常走开发机），但开发机上的静态文件里
// 本机构建也有的那些改由本机文件应答。没设时什么也不做，测的就是开发机上已部署的版本。
import { existsSync, readFileSync, statSync } from "node:fs";
import { extname, join, normalize } from "node:path";
import type { BrowserContext } from "@playwright/test";

const TYPES: Readonly<Record<string, string>> = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".webp": "image/webp",
  ".wasm": "application/wasm",
};

/** 接口与连接路径不改道（接口地址见 web/src/app/account/services.ts，WebSocket 走 routeWebSocket 另管）。 */
const PASS_THROUGH = /^\/(api|ws|healthz)(\/|$)/u;

/**
 * 页面由本机文件应答后，Chrome 把它当公网来源，按本地网络访问规则拦它到内网地址的 WebSocket
 * （ERR_BLOCKED_BY_LOCAL_NETWORK_ACCESS_CHECKS）。只在用本机构建时关掉这几项检查。
 */
export const LOCAL_DIST_LAUNCH_ARGS: readonly string[] = ["--disable-features=LocalNetworkAccessChecks,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights"];

export function localDistDir(): string | null {
  const dir = process.env["SHJ_LOCAL_DIST"];
  return dir !== undefined && dir !== "" ? dir : null;
}

export async function serveLocalDist(context: BrowserContext): Promise<void> {
  const dir = localDistDir();
  if (dir === null) return;
  await context.route("**/*", async (route) => {
    const url = new URL(route.request().url());
    // 页面由本机文件应答后，Chrome 按私有网络访问规则拦它对内网地址的直接请求；其余请求也经 Playwright 取回再应答。
    const passThrough = async (): Promise<void> => route.fulfill({ response: await route.fetch() });
    if (PASS_THROUGH.test(url.pathname)) return passThrough();
    const rel = url.pathname === "/" ? "index.html" : decodeURIComponent(url.pathname.slice(1));
    const file = normalize(join(dir, rel));
    if (!file.startsWith(normalize(dir)) || !existsSync(file) || !statSync(file).isFile()) return passThrough();
    return route.fulfill({ status: 200, body: readFileSync(file), contentType: TYPES[extname(file)] ?? "application/octet-stream" });
  });
}
