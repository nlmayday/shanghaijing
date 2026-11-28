// 计算接口客户端：POST /shj.v1.CalcService/<方法>，protojson 进出（proto/shj/v1/gm_calc.proto）。
// 返回值统一成结果区的五种状态之一；异步任务自动用 GetJob 轮询到完成。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";

export const ROUTE_PREFIX = "/shj.v1.CalcService/";
const POLL_MS = 500;

export type ResultState =
  | { readonly kind: "empty" }
  | { readonly kind: "loading"; readonly progressBps?: number }
  | { readonly kind: "ok"; readonly request: JsonObject; readonly response: JsonObject }
  | { readonly kind: "error"; readonly code: string; readonly detail: string }
  | { readonly kind: "disabled"; readonly detail: string };

export type Fetcher = (input: string, init: RequestInit) => Promise<Response>;

interface CallOptions {
  readonly fetcher?: Fetcher;
  readonly sleep?: (ms: number) => Promise<void>;
  readonly onProgress?: (bps: number) => void;
}

const RESULT_KEYS: Readonly<Record<string, string>> = {
  SimulateLoot: "loot",
  CalcMatchDuration: "matchDuration",
  QueryCombatMatrix: "combatMatrix",
  CalcGraduationCycle: "graduation",
  RecomputeWithOverrides: "recompute",
};

function isObject(v: JsonValue | undefined): v is JsonObject {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

async function post(fetcher: Fetcher, method: string, body: JsonObject): Promise<{ ok: boolean; json: JsonObject }> {
  const res = await fetcher(ROUTE_PREFIX + method, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  let json: JsonValue;
  try {
    json = (await res.json()) as JsonValue;
  } catch {
    json = { code: "ERROR_CODE_INTERNAL", detail: `HTTP ${res.status}` };
  }
  return { ok: res.ok, json: isObject(json) ? json : {} };
}

function errorState(json: JsonObject): ResultState {
  const code = typeof json.code === "string" ? json.code : "ERROR_CODE_INTERNAL";
  const detail = typeof json.detail === "string" ? json.detail : "";
  return code === "ERROR_CODE_NOT_IMPLEMENTED" ? { kind: "disabled", detail } : { kind: "error", code, detail };
}

function jobOf(json: JsonObject): JsonObject | undefined {
  return isObject(json.job) ? json.job : undefined;
}

/** 任务响应除 meta 与 job 外还有字段，即已带结果。 */
function hasResult(json: JsonObject): boolean {
  return Object.keys(json).some((k) => k !== "meta" && k !== "job");
}

/** 调用一个计算方法；异步任务轮询到完成后返回任务结果。 */
export async function callCalc(method: string, request: JsonObject, opts: CallOptions = {}): Promise<ResultState> {
  const fetcher = opts.fetcher ?? ((i, init) => fetch(i, init));
  const sleep = opts.sleep ?? ((ms) => new Promise<void>((r) => setTimeout(r, ms)));
  try {
    const first = await post(fetcher, method, request);
    if (!first.ok) return errorState(first.json);
    let job = jobOf(first.json);
    if (!job || typeof job.jobId !== "string" || (job.state === "JOB_STATE_DONE" && hasResult(first.json))) {
      return { kind: "ok", request, response: first.json };
    }
    const jobId = job.jobId;
    // 命中缓存时首个响应可能已是 DONE 但不含结果：不等待，直接取一次结果。
    let wait = job.state !== "JOB_STATE_DONE";
    for (;;) {
      if (job?.state === "JOB_STATE_FAILED") {
        return { kind: "error", code: "JOB_STATE_FAILED", detail: typeof job.errorDetail === "string" ? job.errorDetail : "" };
      }
      if (wait) {
        opts.onProgress?.(typeof job?.progressBps === "number" ? job.progressBps : 0);
        await sleep(POLL_MS);
      }
      wait = true;
      const next = await post(fetcher, "GetJob", { jobId });
      if (!next.ok) return errorState(next.json);
      job = jobOf(next.json);
      const key = RESULT_KEYS[method];
      const result = key ? next.json[key] : undefined;
      if (job?.state === "JOB_STATE_DONE" && isObject(result)) {
        return { kind: "ok", request, response: result };
      }
    }
  } catch (e) {
    return { kind: "error", code: "NETWORK", detail: e instanceof Error ? e.message : String(e) };
  }
}
