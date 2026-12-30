// GM 测试页（P2-D09）的接口调用：同源 POST /shj.v1.GmDebugService/<方法>，protojson 进出。
// GM 钥匙由操作者粘贴，只在内存里（不写 localStorage、sessionStorage、cookie，刷新即清），只发往同源 GM 路由，
// 不打进控制台，报错原文里出现时遮掉。GM 会话每次打开页面随机生成，操作者由使用者填写。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";

export const GM_PREFIX = "/shj.v1.GmDebugService/";

export interface ArenaCtx {
  readonly key: string;
  readonly session: string;
  readonly operator: string;
}

export type ArenaReply =
  | { readonly ok: true; readonly json: JsonObject }
  | { readonly ok: false; readonly status: number; readonly code: string; readonly detail: string };

function isObject(v: JsonValue | undefined): v is JsonObject {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

const MASK = "***";

function redact(text: string, key: string): string {
  return key ? text.split(key).join(MASK) : text;
}

function headersOf(ctx: ArenaCtx): Record<string, string> {
  const h: Record<string, string> = { "Content-Type": "application/json", "X-Shj-Gm-Session": ctx.session, "X-Shj-Gm-Operator": ctx.operator };
  if (ctx.key) h["X-Shj-Gm-" + "Key"] = ctx.key;
  return h;
}

/** 调一个 GM 方法；失败时原样带回 HTTP 状态、错误码与服务端原文。 */
export async function arenaCall(ctx: ArenaCtx, method: string, body: JsonObject): Promise<ArenaReply> {
  try {
    const res = await fetch(GM_PREFIX + method, {
      method: "POST",
      headers: headersOf(ctx),
      body: JSON.stringify(body),
    });
    let json: JsonValue = {};
    try {
      json = (await res.json()) as JsonValue;
    } catch {
      json = {};
    }
    const obj = isObject(json) ? json : {};
    if (res.ok) return { ok: true, json: obj };
    const code = typeof obj.code === "string" ? obj.code : `HTTP_${res.status}`;
    const detail = typeof obj.detail === "string" ? obj.detail : typeof obj.error === "string" ? obj.error : "";
    return { ok: false, status: res.status, code: redact(code, ctx.key), detail: redact(detail, ctx.key) };
  } catch (e) {
    return { ok: false, status: 0, code: "NETWORK", detail: redact(e instanceof Error ? e.message : String(e), ctx.key) };
  }
}

/** 随机串：只用 getRandomValues（内网 http 不是安全上下文，没有 crypto.randomUUID）。 */
function randomDigits(): string {
  return [...crypto.getRandomValues(new Uint32Array(4))].map(String).join("");
}

/** 新的 GM 会话 ID（可见 ASCII，服务端限 64 字符）。 */
export function newSession(): string {
  return `arena-${randomDigits()}`;
}

/** 新的资产命令 request_id（服务端限 128 字符）；每次点击一个新的。 */
export function newRequestId(prefix: string): string {
  return `${prefix}-${randomDigits()}`;
}
