// 端到端用例的固定账号：按用途各一个，第一次用到时注册并记到 SHJ_E2E_ACCOUNTS 指向的文件
// （make e2e 指向主检出目录的 var/e2e/accounts.json，不进 git），之后复用，避免每次注册撞上按 IP 限次。
// 没设该变量时只留在内存（每次运行重新注册）。口令随机生成，只存在这个本地文件里。
import { randomBytes } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import { expect, type APIRequestContext } from "@playwright/test";

export const ACCOUNT_API = "/shj.v1.AccountService/";
const DEVICE = { deviceId: "e2e-accounts", clientBuild: "e2e" } as const;

export interface Credentials {
  readonly accountName: string;
  readonly password: string;
}

/** 重用请求号用例的探针：一个已建出的角色的请求号与名字。 */
export interface ReuseProbe {
  readonly requestId: string;
  readonly name: string;
}

interface Entry extends Credentials {
  readonly reuse?: ReuseProbe;
  /** 哪一次运行（SHJ_E2E_RUN，global-setup.ts 设）把这个号备好了（新注册并走完教学，tutorial-run.ts）。 */
  readonly preparedRun?: string;
}

type Store = Record<string, Entry>;

const FILE = process.env["SHJ_E2E_ACCOUNTS"] ?? "";
let memory: Store = {};

function load(): Store {
  if (FILE === "" || !existsSync(FILE)) return memory;
  return JSON.parse(readFileSync(FILE, "utf8")) as Store;
}

function save(store: Store): void {
  memory = store;
  if (FILE === "") return;
  mkdirSync(dirname(FILE), { recursive: true });
  writeFileSync(FILE, `${JSON.stringify(store, null, 2)}\n`, { mode: 0o600 });
}

/** 这个用途的号是不是本次运行备好的：worker 在用例失败后会重启、内存清空，所以记在账号文件里。 */
export function preparedIn(role: string, run: string): boolean {
  return load()[role]?.preparedRun === run;
}

export function markPrepared(role: string, run: string): void {
  const store = load();
  const entry = store[role];
  if (entry !== undefined) save({ ...store, [role]: { ...entry, preparedRun: run } });
}

export async function call(request: APIRequestContext, method: string, body: object, token = ""): Promise<{ status: number; json: Record<string, unknown> }> {
  const res = await request.post(ACCOUNT_API + method, {
    data: body,
    headers: token === "" ? {} : { Authorization: `Bearer ${token}` },
  });
  return { status: res.status(), json: (await res.json()) as Record<string, unknown> };
}

/** 用途 role 的账号：有记录就复用，否则注册一个并记下。 */
export async function account(request: APIRequestContext, role: string): Promise<Credentials> {
  const known = load()[role];
  if (known !== undefined) return known;
  return freshAccount(request, role);
}

/**
 * 每次注册一个新号并替换这个用途记着的号：用例不依赖共用号的历史状态（背包被走查的掉落塞满等，总指挥 2026-12-26）。
 * 注册按 IP 限次（ACCOUNT-AUTH-RATE-V1：每小时 10 个），只给依赖干净状态的用例用，其余照旧复用固定账号。
 * 走玩家注册建的号不带 is_test，产出的资产不算测试资产：不要用它测“测试资产不能进市场、交易”这类拦截（后端 2026-12-26）。
 */
export async function freshAccount(request: APIRequestContext, role: string): Promise<Credentials> {
  const fresh = { accountName: `e2e_${randomBytes(5).toString("hex")}`, password: randomBytes(12).toString("base64url") };
  // P2-B18：注册要带当前协议版本，先向服务端取（e2e 账号同样走同意协议的流程）。
  const agreement = await call(request, "GetRegistrationAgreement", {});
  const agreementVersion = Number(agreement.json["agreementVersion"] ?? 0);
  expect(agreementVersion, `取注册协议失败：${agreement.status} ${JSON.stringify(agreement.json)}`).toBeGreaterThan(0);
  const reg = await call(request, "Register", { requestId: `e2e-reg-${fresh.accountName}`, ...fresh, ...DEVICE, agreementVersion });
  expect(reg.status, `注册 ${role} 账号失败：${JSON.stringify(reg.json)}`).toBe(200);
  save({ ...load(), [role]: fresh });
  return fresh;
}

export async function apiToken(request: APIRequestContext, role: string): Promise<string> {
  // 只发账号名与口令：账号记录里还存着上次运行的 reuse 探针，整条展开会让服务端按未知字段拒绝（400 not valid protojson）。
  const { accountName, password } = await account(request, role);
  const login = await call(request, "Login", { accountName, password, ...DEVICE });
  // 上次运行的角色可能还在线（断线宽限内）：顶号确认后再取会话。
  if (login.json["outcome"] === "LOGIN_OUTCOME_TAKEOVER_REQUIRED") {
    const t = await call(request, "ConfirmTakeover", { takeoverToken: login.json["takeoverToken"], confirm: true });
    const token = String(t.json["sessionToken"] ?? "");
    expect(token, `顶号 ${role} 账号失败：${t.status} ${JSON.stringify(t.json)}`).not.toBe("");
    return token;
  }
  const token = String(login.json["sessionToken"] ?? "");
  expect(token, `登录 ${role} 账号失败：${login.status} ${JSON.stringify(login.json)}`).not.toBe("");
  return token;
}

export function reuseProbe(role: string): ReuseProbe | undefined {
  return load()[role]?.reuse;
}

export function saveReuseProbe(role: string, probe: ReuseProbe): void {
  const store = load();
  const entry = store[role];
  if (entry === undefined) throw new Error(`没有 ${role} 账号`);
  save({ ...store, [role]: { ...entry, reuse: probe } });
}

/** 角色名全服唯一：每次取 6 个随机常用汉字（U+4E00 起 2048 个）。 */
/** e2e 角色名用的常用字（58 个）：名字要一眼看出是测试角色，不能像乱码（总指挥 2026-12-02，用户试玩反馈）。 */
const READABLE = "甲乙丙丁戊己庚辛壬癸子丑寅卯辰巳午未申酉戌亥东南西北春夏秋冬山水云风石木金火土月日星天地青白红黄松竹梅兰江河湖海林泉";

/** 测试角色名：“测试”加 4 个常用字（6 个汉字，符合 2–8 个汉字的规则），58^4（约 1100 万）种组合，足够避开重名。 */
export function randomHanName(): string {
  return `测试${Array.from(randomBytes(4), (b) => READABLE[b % READABLE.length] ?? "甲").join("")}`;
}
