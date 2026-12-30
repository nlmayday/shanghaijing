// P2-C16 试玩清单里靠 GM 加速的步骤用的 GmDebugService 调用（JSON over HTTP，同 ops 的 GM 测试页 #/arena）。
// 地址：开发机 ops 页同源前缀（SHJ_OPS_URL，没给时 SHJ_DEV_HOST 加 ops 端口），后端 2026-12-31 确认。
// 口令只从环境变量 SHJ_GM_KEY 读（由后端注入），不写文件、不打日志；错误信息里出现口令一律换成 ***。
// 只对 GM 测试号（验收甲、乙，testAccount=true）写；正式号的写会被服务端拒绝（GM_NOT_TEST_ACCOUNT）。
import { randomBytes } from "node:crypto";
import { expect, type APIRequestContext } from "@playwright/test";

const OPS_PORT = 18010;
const GM_PREFIX = "/shj.v1.GmDebugService/";
const OPERATOR = "e2e-c16";
const SESSION = `c16-${randomBytes(6).toString("hex")}`;

export const GM_KEY_MISSING = "没有 SHJ_GM_KEY（GM 口令只在后端手里，由后端注入后实跑）";

function gmKey(): string {
  return process.env["SHJ_GM_KEY"] ?? "";
}

export function hasGmKey(): boolean {
  return gmKey() !== "";
}

export function opsBaseURL(): string {
  const direct = process.env["SHJ_OPS_URL"];
  if (direct) return direct;
  const host = process.env["SHJ_DEV_HOST"];
  if (host) return `http://${host}:${OPS_PORT}`;
  throw new Error("设置 SHJ_OPS_URL 或 SHJ_DEV_HOST，指向开发机 ops 页");
}

export function newRequestId(prefix: string): string {
  return `${prefix}-${randomBytes(8).toString("hex")}`;
}

const redact = (s: string): string => {
  const key = gmKey();
  return key === "" ? s : s.split(key).join("***");
};

export interface GmReply {
  readonly status: number;
  readonly json: Record<string, unknown>;
}

/** 调一个 GM 方法；不判断成败，由调用方断言。 */
export async function gmCall(request: APIRequestContext, method: string, body: object): Promise<GmReply> {
  const res = await request.post(opsBaseURL() + GM_PREFIX + method, {
    data: body,
    headers: { "X-Shj-Gm-Key": gmKey(), "X-Shj-Gm-Session": SESSION, "X-Shj-Gm-Operator": OPERATOR },
  });
  const text = await res.text();
  let json: Record<string, unknown> = {};
  try {
    json = JSON.parse(text) as Record<string, unknown>;
  } catch {
    json = { code: `HTTP_${res.status()}`, detail: redact(text.slice(0, 200)) };
  }
  return { status: res.status(), json };
}

/** 调用并要求 200 且资产结果成功（有 result 字段的写命令）。 */
export async function gmOk(request: APIRequestContext, method: string, body: object): Promise<Record<string, unknown>> {
  const r = await gmCall(request, method, body);
  const result = (r.json["result"] as { result?: string } | undefined)?.result;
  const ok = r.status === 200 && (result === undefined || result === "ASSET_RESULT_SUCCESS");
  expect(ok, `GM ${method} 失败：${r.status} ${redact(JSON.stringify(r.json)).slice(0, 400)}`).toBe(true);
  return r.json;
}

export interface GmItem {
  readonly instanceId: string;
  readonly templateId: string;
  readonly location: string;
  readonly testMarked: boolean;
}

export interface GmStack {
  readonly stackId: string;
  readonly templateId: string;
  readonly amount: number;
  readonly location: string;
}

export interface GmCharacter {
  readonly characterId: string;
  readonly testAccount: boolean;
  readonly node: number;
  readonly cultivation: number;
  readonly wallets: ReadonlyMap<string, bigint>;
  readonly items: readonly GmItem[];
  readonly stacks: readonly GmStack[];
  readonly quests: ReadonlyMap<string, string>;
}

const rows = (v: unknown): Record<string, unknown>[] => (Array.isArray(v) ? v.filter((x): x is Record<string, unknown> => typeof x === "object" && x !== null) : []);
// protojson 不输出 0 值字段：缺省一律按 0、空串、false。
const num = (v: unknown): number => Number(v ?? 0);
const str = (v: unknown): string => (v === undefined || v === null ? "" : String(v));

/** InspectCharacter 的只读结果（资产断言读服务端，C16“资产断言一律读服务端”）。 */
export function characterOf(json: Record<string, unknown>): GmCharacter {
  const assets = (json["assets"] ?? {}) as Record<string, unknown>;
  return {
    characterId: str(json["characterId"]),
    testAccount: json["testAccount"] === true,
    node: num(json["node"]),
    cultivation: num(json["cultivation"]),
    wallets: new Map(rows(assets["wallets"]).map((w) => [str(w["currencyId"]).toLowerCase(), BigInt(str(w["balance"]) || "0")])),
    items: rows(assets["items"]).map((i) => ({ instanceId: str(i["instanceId"]), templateId: str(i["templateId"]), location: str(i["location"]), testMarked: i["testMarked"] === true })),
    stacks: rows(assets["stacks"]).map((s) => ({ stackId: str(s["stackId"]), templateId: str(s["templateId"]), amount: num(s["amount"]), location: str(s["location"]) })),
    quests: new Map(rows(json["quests"]).map((q) => [str(q["questId"]), str(q["state"])])),
  };
}

export async function inspectByName(request: APIRequestContext, name: string): Promise<GmCharacter> {
  const c = characterOf(await gmOk(request, "InspectCharacter", { name }));
  expect(c.testAccount, `${name} 不是测试号，GM 步骤只对测试号做`).toBe(true);
  return c;
}

export async function inspect(request: APIRequestContext, characterId: string): Promise<GmCharacter> {
  return characterOf(await gmOk(request, "InspectCharacter", { characterId }));
}

/** 设境界节点（可降，ISS-408 起降节点同时把背包、仓库容量重设为目标节点的配置值）。 */
export async function setNode(request: APIRequestContext, characterId: string, node: number): Promise<void> {
  await gmOk(request, "SetTestRealmNode", { characterId, requestId: newRequestId("c16-node"), node });
}

/** 给修为（走 GrantTestItems 的 cultivation，按字符串发 int64）。 */
export async function grantCultivation(request: APIRequestContext, characterId: string, amount: number): Promise<Record<string, unknown>> {
  return gmOk(request, "GrantTestItems", { characterId, requestId: newRequestId("c16-cult"), cultivation: String(amount) });
}

export async function setQuest(request: APIRequestContext, characterId: string, questId: string, target: "ACTIVE" | "COMPLETABLE" | "ABANDONED"): Promise<void> {
  await gmOk(request, "SetTestQuestState", { characterId, requestId: newRequestId("c16-quest"), questId, state: target });
}

/** 发堆叠物品（GrantTestItems 的 stacks；超过单格上限服务端自动分堆，每堆占一格）。 */
export async function grantStack(request: APIRequestContext, characterId: string, templateId: string, amount: number): Promise<Record<string, unknown>> {
  return gmOk(request, "GrantTestItems", { characterId, requestId: newRequestId("c16-stack"), stacks: [{ templateId, amount: String(amount) }] });
}

// ── 第 14 步（狐王）用的 GmDebugService 调试命令。只对 GM 测试号与 GM 刷出来的怪发（后端 2026-12-31）。 ──

/** 世界地图分线 1 的实例 ID（服务端 world/runtime.go instanceID：“地图 ID#1”）。 */
export const instanceOf = (mapId: string): string => `${mapId}#1`;

const MM_PER_M = 1000;
const vec = (p: { readonly x: number; readonly y: number }): { xMm: number; yMm: number } => ({ xMm: Math.round(p.x * MM_PER_M), yMm: Math.round(p.y * MM_PER_M) });

export async function teleport(request: APIRequestContext, characterId: string, mapInstanceId: string, at: { readonly x: number; readonly y: number }): Promise<void> {
  await gmOk(request, "Teleport", { target: { characterId }, mapInstanceId, position: vec(at) });
}

export async function setInvincible(request: APIRequestContext, characterId: string, enabled: boolean): Promise<void> {
  await gmOk(request, "SetInvincible", { target: { characterId }, enabled });
}

/** 刷怪，返回实体 ID（十进制串，与开发探针 entities() 的 id 同一写法）。 */
export async function spawnMonster(request: APIRequestContext, mapInstanceId: string, templateId: string, at: { readonly x: number; readonly y: number }): Promise<string[]> {
  const json = await gmOk(request, "SpawnMonster", { mapInstanceId, templateId, count: 1, position: vec(at) });
  const ids = json["entityIds"];
  return Array.isArray(ids) ? ids.map(String) : [];
}

/** 把 GM 刷出来的怪的属性压低（收尾打死它用；只对 GM 刷的怪发）。 */
export async function weakenSpawned(request: APIRequestContext, mapInstanceId: string, entityId: string, overrides: Record<string, number>): Promise<void> {
  const stats = Object.entries(overrides).map(([statId, value]) => ({ statId, value: String(value) }));
  await gmOk(request, "SetAttributes", { target: { entity: { mapInstanceId, entityId } }, overrides: stats, replaceAll: true });
}

/** 删掉 GM 刷出来的实体（ISS-411）：不结算、不掉落，以 DESPAWNED 离开视野。只对 GM 刷的怪有效，自然怪与玩家回 403。 */
export async function despawn(request: APIRequestContext, mapInstanceId: string, entityId: string): Promise<GmReply> {
  return gmCall(request, "DespawnEntity", { mapInstanceId, entityId });
}
