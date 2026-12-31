// 试验场页接口（P1-D16）。两种环境：
// - 本机试验场（make range）：ops 开发服务把 /range/ 转给本机游戏服；GM 路由走 /range/v1/gm/<方法>，
//   由游戏服以测试角色自己的 GM 会话转发（浏览器不拿口令）；保存用例走 /range/v1/save-case。
// - 开发机：同源 /shj.v1.GmDebugService/<方法>，请求头带 GM 口令、会话与操作者。
// 请求与回复都是 JSON（protojson 或纯 JSON），页面只显示服务端结果，不计算数值。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";

export type RangeConn =
  | { readonly kind: "local" }
  | { readonly kind: "dev"; readonly key: string; readonly session: string; readonly operator: string };

export type Reply =
  | { readonly ok: true; readonly json: JsonObject }
  | { readonly ok: false; readonly code: string; readonly detail: string; readonly status?: number };

export const GM_PREFIX = "/shj.v1.GmDebugService/";
export const LOCAL_GM_PREFIX = "/range/v1/gm/";
export const LOCAL_SESSION = "/range/v1/session";
export const LOCAL_SAVE_CASE = "/range/v1/save-case";
export const LOCAL_RELOAD = "/range/v1/reload-config";

function isObject(v: JsonValue | undefined): v is JsonObject {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function headersOf(conn: RangeConn): Record<string, string> {
  const h: Record<string, string> = { "Content-Type": "application/json" };
  if (conn.kind === "dev") {
    h["X-Shj-Gm-Key"] = conn.key;
    h["X-Shj-Gm-Session"] = conn.session;
    h["X-Shj-Gm-Operator"] = conn.operator;
  }
  return h;
}

/** 把 gmapi 的 {code, detail} 与本机路由的 {error, code} 统一成 Reply。 */
function errorOf(status: number, json: JsonObject): Reply {
  const code = typeof json.code === "string" ? json.code : `HTTP_${status}`;
  const detail = typeof json.detail === "string" ? json.detail : typeof json.error === "string" ? json.error : "";
  const errors = Array.isArray(json.errors) ? json.errors.map(String).join("\n") : "";
  return { ok: false, code, detail: [detail, errors].filter(Boolean).join("\n"), status };
}

async function post(url: string, headers: Record<string, string>, body: JsonObject): Promise<Reply> {
  try {
    const res = await fetch(url, { method: "POST", headers, body: JSON.stringify(body) });
    let json: JsonValue;
    try {
      json = (await res.json()) as JsonValue;
    } catch {
      json = {};
    }
    const obj = isObject(json) ? json : {};
    return res.ok ? { ok: true, json: obj } : errorOf(res.status, obj);
  } catch (e) {
    return { ok: false, code: "NETWORK", detail: e instanceof Error ? e.message : String(e) };
  }
}

function gmUrl(conn: RangeConn, method: string): string {
  return (conn.kind === "local" ? LOCAL_GM_PREFIX : GM_PREFIX) + method;
}

/** 调一个 GM 调试路由。 */
export function gm(conn: RangeConn, method: string, body: JsonObject): Promise<Reply> {
  return post(gmUrl(conn, method), headersOf(conn), body);
}

export interface RangeSession {
  readonly instance: string;
  readonly characterId: string;
}

/** 连上试验场：本机取测试角色与其试验场；开发机以本会话 OpenRange（已开则返回同一个）。 */
export async function connect(conn: RangeConn): Promise<{ session?: RangeSession; error?: Reply }> {
  if (conn.kind === "local") {
    const r = await post(LOCAL_SESSION, headersOf(conn), {});
    if (!r.ok) return { error: r };
    return { session: { instance: String(r.json.map_instance_id ?? ""), characterId: String(r.json.character_id ?? "") } };
  }
  const r = await gm(conn, "OpenRange", {});
  if (!r.ok) return { error: r };
  return { session: { instance: String(r.json.mapInstanceId ?? ""), characterId: "" } };
}

/** 保存为用例：本机走 /range/v1/save-case，开发机走 GM 的 SaveRangeCase。 */
export function saveCase(conn: RangeConn, instance: string, req: JsonObject): Promise<Reply> {
  if (conn.kind === "local") return post(LOCAL_SAVE_CASE, headersOf(conn), req);
  return gm(conn, "SaveRangeCase", { ...req, mapInstanceId: instance });
}

/** 重新加载配置：只有本机试验场有页面入口。 */
export function reloadConfig(): Promise<Reply> {
  return post(LOCAL_RELOAD, headersOf({ kind: "local" }), {});
}

/** protojson 的 bytes（base64）解成 UTF-8 文本。 */
export function decodeBytes(b64: string): string {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return new TextDecoder().decode(out);
}

/** UTF-8 文本编成 protojson 的 bytes（base64）。 */
export function encodeBytes(text: string): string {
  let bin = "";
  for (const b of new TextEncoder().encode(text)) bin += String.fromCharCode(b);
  return btoa(bin);
}

/** 订阅按行输出的流（SubscribeCombatEvents）；signal 中止即结束。 */
export async function stream(
  conn: RangeConn,
  method: string,
  body: JsonObject,
  onLine: (json: JsonObject) => void,
  signal: AbortSignal,
): Promise<Reply> {
  try {
    const res = await fetch(gmUrl(conn, method), { method: "POST", headers: headersOf(conn), body: JSON.stringify(body), signal });
    if (!res.ok || !res.body) {
      const json = (await res.json().catch(() => ({}))) as JsonValue;
      return errorOf(res.status, isObject(json) ? json : {});
    }
    const reader = res.body.getReader();
    const dec = new TextDecoder();
    let buf = "";
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      const lines = buf.split("\n");
      buf = lines.pop() ?? "";
      for (const l of lines) {
        if (!l.trim()) continue;
        const json = JSON.parse(l) as JsonValue;
        if (isObject(json)) onLine(json);
      }
    }
    return { ok: true, json: {} };
  } catch (e) {
    if (signal.aborted) return { ok: true, json: {} };
    return { ok: false, code: "NETWORK", detail: e instanceof Error ? e.message : String(e) };
  }
}

/** 浏览器下载一段文本。 */
export function browserDownload(name: string, text: string): void {
  const url = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
}

/** 读入用户选的文件为文本（FileReader，旧环境也可用）。 */
export function readText(f: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result ?? ""));
    r.onerror = () => reject(r.error ?? new Error("read"));
    r.readAsText(f);
  });
}
