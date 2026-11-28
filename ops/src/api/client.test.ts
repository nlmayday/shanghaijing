import { describe, expect, it } from "vitest";
import { callCalc, type Fetcher } from "./client";

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

describe("计算接口客户端", () => {
  it("正常响应进 ok 状态", async () => {
    const calls: string[] = [];
    const fetcher: Fetcher = async (input, init) => {
      calls.push(`${input} ${String(init.body)}`);
      return reply(200, { meta: { configHash: "ab" }, normalDamage: "106" });
    };
    const r = await callCalc("CalcDamage", { sceneType: "PVE" }, { fetcher });
    expect(r).toEqual({ kind: "ok", request: { sceneType: "PVE" }, response: { meta: { configHash: "ab" }, normalDamage: "106" } });
    expect(calls).toEqual(['/shj.v1.CalcService/CalcDamage {"sceneType":"PVE"}']);
  });

  it("NOT_IMPLEMENTED 进禁用状态并带上等哪条任务", async () => {
    const fetcher: Fetcher = async () => reply(501, { code: "ERROR_CODE_NOT_IMPLEMENTED", detail: "等 P0-D11" });
    expect(await callCalc("CalcMatchDuration", {}, { fetcher })).toEqual({ kind: "disabled", detail: "等 P0-D11" });
  });

  it("其他错误进错误状态；网络失败也是错误", async () => {
    const bad: Fetcher = async () => reply(400, { code: "ERROR_CODE_INVALID_ARGUMENT", detail: "scene" });
    expect(await callCalc("CalcDamage", {}, { fetcher: bad })).toEqual({ kind: "error", code: "ERROR_CODE_INVALID_ARGUMENT", detail: "scene" });
    const down: Fetcher = async () => {
      throw new Error("offline");
    };
    expect(await callCalc("CalcDamage", {}, { fetcher: down })).toMatchObject({ kind: "error", code: "NETWORK" });
  });

  it("异步任务轮询 GetJob 到完成，取任务结果", async () => {
    const replies = [
      reply(200, { job: { jobId: "job-1", state: "JOB_STATE_RUNNING", progressBps: 1000 } }),
      reply(200, { job: { jobId: "job-1", state: "JOB_STATE_RUNNING", progressBps: 5000 } }),
      reply(200, { job: { jobId: "job-1", state: "JOB_STATE_DONE" }, loot: { samples: "1000000" } }),
    ];
    const bodies: string[] = [];
    const fetcher: Fetcher = async (_i, init) => {
      bodies.push(String(init.body));
      const r = replies.shift();
      if (!r) throw new Error("too many calls");
      return r;
    };
    const progress: number[] = [];
    const r = await callCalc("SimulateLoot", { node: 1 }, { fetcher, sleep: async () => undefined, onProgress: (p) => progress.push(p) });
    expect(r).toEqual({ kind: "ok", request: { node: 1 }, response: { samples: "1000000" } });
    expect(bodies.slice(1)).toEqual(['{"jobId":"job-1"}', '{"jobId":"job-1"}']);
    expect(progress).toEqual([1000, 5000]);
  });

  it("命中缓存：首个响应已是 DONE 但不含结果时，再用 GetJob 取一次结果", async () => {
    const replies = [
      reply(200, { meta: { configHash: "ab" }, job: { jobId: "job-9", state: "JOB_STATE_DONE", cacheHit: true } }),
      reply(200, { job: { jobId: "job-9", state: "JOB_STATE_DONE" }, combatMatrix: { totalCells: 128 } }),
    ];
    const bodies: string[] = [];
    const fetcher: Fetcher = async (_i, init) => {
      bodies.push(String(init.body));
      return replies.shift() ?? reply(500, {});
    };
    const r = await callCalc("QueryCombatMatrix", {}, { fetcher, sleep: async () => undefined });
    expect(r).toEqual({ kind: "ok", request: {}, response: { totalCells: 128 } });
    expect(bodies.slice(1)).toEqual(['{"jobId":"job-9"}']);
  });

  it("命中缓存且首个响应已带结果时直接用它", async () => {
    const body = { meta: { configHash: "ab" }, job: { jobId: "job-9", state: "JOB_STATE_DONE", cacheHit: true }, totalCells: 128 };
    const calls: string[] = [];
    const fetcher: Fetcher = async (input) => {
      calls.push(String(input));
      return reply(200, body);
    };
    expect(await callCalc("QueryCombatMatrix", {}, { fetcher })).toEqual({ kind: "ok", request: {}, response: body });
    expect(calls).toHaveLength(1);
  });

  it("任务失败进错误状态", async () => {
    const replies = [reply(200, { job: { jobId: "j", state: "JOB_STATE_QUEUED" } }), reply(200, { job: { jobId: "j", state: "JOB_STATE_FAILED", errorDetail: "boom" } })];
    const fetcher: Fetcher = async () => replies.shift() ?? reply(500, {});
    expect(await callCalc("SimulateLoot", {}, { fetcher, sleep: async () => undefined })).toEqual({ kind: "error", code: "JOB_STATE_FAILED", detail: "boom" });
  });
});
