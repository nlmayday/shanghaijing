// @vitest-environment jsdom
// GM 测试页（P2-D09）：口令只在内存、只发同源 GM 路由；正式账号被拒时错误原样显示；各面板拼对请求。接口全部用替身。
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ARENA_FIELD_ERRORS, ARENA_TEXT } from "../i18n/arena";
import { ArenaPage } from "./ArenaPage";

interface Seen {
  readonly url: string;
  readonly headers: Record<string, string>;
  readonly body: Record<string, unknown>;
}

type Reply = { status?: number; json: unknown };

function stub(replies: Record<string, Reply | Reply[]>): Seen[] {
  const seen: Seen[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    seen.push({ url, headers: (init.headers ?? {}) as Record<string, string>, body: JSON.parse(String(init.body ?? "{}")) });
    const method = url.split("/").pop() ?? "";
    const r = replies[method];
    const one = Array.isArray(r) ? r.shift() : r;
    if (!one) return new Response(JSON.stringify({ code: "ERROR_CODE_INVALID_ARGUMENT", detail: "unknown" }), { status: 404 });
    return new Response(JSON.stringify(one.json), { status: one.status ?? 200 });
  });
  return seen;
}

const KEY = "k".repeat(24);
const CHAR = "131695340519690240";

function connect(): void {
  fireEvent.change(screen.getByLabelText(ARENA_TEXT.gmKey), { target: { value: KEY } });
  fireEvent.change(screen.getByLabelText(ARENA_TEXT.operator), { target: { value: "tester" } });
  fireEvent.change(screen.getByLabelText(ARENA_TEXT.characterId), { target: { value: CHAR } });
}

function tab(name: string): void {
  fireEvent.click(screen.getByRole("tab", { name }));
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
});

describe("GM 测试页：口令与提示", () => {
  it("醒目标注只对测试账号生效；口令框是密码样式；口令不进浏览器存储与 cookie", async () => {
    const seen = stub({ InspectCharacter: { json: { characterId: CHAR, testAccount: true, node: 3 } } });
    render(<ArenaPage />);
    expect(screen.getByRole("note").textContent).toBe(ARENA_TEXT.testOnly);
    expect((screen.getByLabelText(ARENA_TEXT.gmKey) as HTMLInputElement).type).toBe("password");
    connect();
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.inspect }));
    await screen.findByText(ARENA_TEXT.yes);
    expect(seen[0]?.url).toBe("/shj.v1.GmDebugService/InspectCharacter");
    expect(seen[0]?.headers["X-Shj-Gm-Key"]).toBe(KEY);
    expect(seen[0]?.headers["X-Shj-Gm-Operator"]).toBe("tester");
    expect(seen[0]?.headers["X-Shj-Gm-Session"]).toMatch(/^arena-/);
    expect(seen[0]?.body).toEqual({ characterId: CHAR });
    const stored = [...Object.values({ ...localStorage }), ...Object.values({ ...sessionStorage }), document.cookie].join("|");
    expect(stored).not.toContain(KEY);
    expect(document.body.textContent).not.toContain(KEY);
  });
});

describe("GM 测试页：按名字查", () => {
  it("按角色名查询，回复的角色 ID 填回角色 ID 框，后续操作用它", async () => {
    const seen = stub({ InspectCharacter: { json: { characterId: CHAR, testAccount: true } } });
    render(<ArenaPage />);
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.gmKey), { target: { value: KEY } });
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.operator), { target: { value: "tester" } });
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.characterName), { target: { value: " 验收甲 " } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.inspectByName }));
    await waitFor(() => expect((screen.getByLabelText(ARENA_TEXT.characterId) as HTMLInputElement).value).toBe(CHAR));
    expect(seen[0]?.body).toEqual({ name: "验收甲" });
  });

  it("名字为空：显示字段错，不调接口", async () => {
    const seen = stub({});
    render(<ArenaPage />);
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.inspectByName }));
    expect((await screen.findByRole("alert")).textContent).toContain(ARENA_FIELD_ERRORS.name);
    expect(seen).toEqual([]);
  });
});

describe("GM 测试页：发放", () => {
  it("正式账号被拒：显示 HTTP 403、错误码、服务端原文与“只能对测试账号操作”", async () => {
    stub({ GrantTestItems: { status: 403, json: { code: "ERROR_CODE_GM_NOT_TEST_ACCOUNT", detail: "character 9 is not on a test account" } } });
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabGrant);
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.cultivationLabel), { target: { value: "100" } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.grant }));
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("403");
    expect(alert.textContent).toContain("ERROR_CODE_GM_NOT_TEST_ACCOUNT");
    expect(alert.textContent).toContain("character 9 is not on a test account");
    expect(alert.textContent).toContain(ARENA_TEXT.rejectedNotTest);
  });

  it("表单不成形：显示字段错，不调接口", async () => {
    const seen = stub({});
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabGrant);
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.grant }));
    expect((await screen.findByRole("alert")).textContent).toContain(ARENA_FIELD_ERRORS.grantEmpty);
    expect(seen).toEqual([]);
  });

  it("成功：请求体带堆叠与 request_id，显示到账行", async () => {
    const seen = stub({
      GrantTestItems: { json: { result: { result: "ASSET_RESULT_SUCCESS", grants: [{ nameKey: "loc.item.potion", refId: "potion_hp_1", amount: "5" }] }, viewRefreshed: true } },
    });
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabGrant);
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.stacksLabel), { target: { value: "potion_hp_1 5" } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.grant }));
    await screen.findByText("potion_hp_1");
    expect(seen[0]?.body.stacks).toEqual([{ templateId: "potion_hp_1", amount: "5", bound: false }]);
    expect(String(seen[0]?.body.requestId)).toMatch(/^grant-/);
  });

  it("HTTP 200 但资产命令被拒：按错误显示原因码", async () => {
    stub({ GrantTestItems: { json: { result: { result: "ASSET_RESULT_REJECTED", errorCode: "ERROR_CODE_BAG_FULL" } } } });
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabGrant);
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.cultivationLabel), { target: { value: "1" } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.grant }));
    expect((await screen.findByRole("alert")).textContent).toContain("ERROR_CODE_BAG_FULL");
  });
});

describe("GM 测试页：穿上装备", () => {
  const INSPECT = {
    characterId: CHAR,
    testAccount: true,
    assets: { items: [{ instanceId: "11", templateId: "eq_lq_wpn_qm", qualityId: "ling", itemLevel: 3, location: "ITEM_LOCATION_BAG", testMarked: true }] },
  };
  const EQUIPPED = {
    result: { result: "ASSET_RESULT_SUCCESS" },
    equipSlot: "weapon",
    panelBefore: [{ statId: "attack", value: "100" }],
    panelAfter: [{ statId: "attack", value: "130" }],
    budget: { totalEpuMicro: "1500000", naturalBudgetEpuMicro: "2000000", withinBudget: true },
  };

  async function equipFlow(reply: unknown): Promise<Seen[]> {
    const seen = stub({ InspectCharacter: { json: INSPECT }, EquipTestItem: { json: reply } });
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabGrant);
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.listBag }));
    await screen.findByRole("option", { name: `eq_lq_wpn_qm · ling · 3 · ${ARENA_TEXT.testTag}` });
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.bagItem), { target: { value: "11" } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.equip }));
    return seen;
  }

  it("列出背包装备，选一件穿上：显示装备位、面板前后对比与预算；在线时没有离线提示", async () => {
    const seen = await equipFlow({ ...EQUIPPED, inWorld: true });
    const row = (await screen.findByText("+30")).closest("tr");
    expect(row && within(row).getByText("attack")).not.toBeNull();
    expect(screen.getByText("weapon")).not.toBeNull();
    expect(screen.getByText("1.5")).not.toBeNull();
    expect(screen.queryByText(ARENA_TEXT.offlinePanel)).toBeNull();
    expect(screen.queryByText(ARENA_TEXT.replayed)).toBeNull();
    const call = seen.find((x) => x.url.endsWith("/EquipTestItem"));
    expect(call?.body).toMatchObject({ characterId: CHAR, itemId: "11" });
    expect(String(call?.body.requestId)).toMatch(/^equip-/);
  });

  it("预算里省略的 int64 字段（proto JSON 不输出 0）按 0 显示", async () => {
    await equipFlow({ ...EQUIPPED, inWorld: true });
    const head = (await screen.findByText(ARENA_TEXT.budgetReserve)).closest("table");
    const cells = head ? within(head).getAllByRole("cell").map((c) => c.textContent) : [];
    expect(cells).toEqual(["1.5", "2", "0", "0", "0", ARENA_TEXT.yes]);
  });

  it("离线重算（inWorld=false）显示提示；重发（replayed=true）显示出来", async () => {
    await equipFlow({ ...EQUIPPED, inWorld: false, replayed: true, panelBefore: [] });
    expect(await screen.findByText(ARENA_TEXT.offlinePanel)).not.toBeNull();
    expect(screen.getByText(ARENA_TEXT.replayed)).not.toBeNull();
  });

  it("用同一请求 ID 重发：穿上前不可点，点后请求体与上一次完全相同", async () => {
    const seen = await equipFlow({ ...EQUIPPED, inWorld: true });
    await screen.findByText("+30");
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.resend }));
    await waitFor(() => expect(seen.filter((x) => x.url.endsWith("/EquipTestItem"))).toHaveLength(2));
    const [first, second] = seen.filter((x) => x.url.endsWith("/EquipTestItem"));
    expect(second?.body).toEqual(first?.body);
  });

  it("还没穿过时重发按钮不可点", () => {
    stub({});
    render(<ArenaPage />);
    tab(ARENA_TEXT.tabGrant);
    expect((screen.getByRole("button", { name: ARENA_TEXT.resend }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("没选装备：显示字段错，不调穿戴接口", async () => {
    const seen = stub({});
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabGrant);
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.equip }));
    expect((await screen.findByRole("alert")).textContent).toContain(ARENA_FIELD_ERRORS.itemId);
    expect(seen).toEqual([]);
  });
});

describe("GM 测试页：成长、任务、抽样", () => {
  it("设节点与给灵石", async () => {
    const seen = stub({
      SetTestRealmNode: { json: { result: { result: "ASSET_RESULT_SUCCESS" }, fromNode: 1, toNode: 4 } },
      GrantTestItems: { json: { result: { result: "ASSET_RESULT_SUCCESS" } } },
    });
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabGrowth);
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.node), { target: { value: "4" } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.setNode }));
    await screen.findByText("1 → 4");
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.amount), { target: { value: "500" } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.give }));
    await waitFor(() => expect(seen).toHaveLength(2));
    expect(seen[0]?.body).toMatchObject({ characterId: CHAR, node: 4 });
    expect(seen[1]?.body.currencies).toEqual([{ currencyId: "spirit_stone", amount: "500" }]);
  });

  it("任务跳转", async () => {
    const seen = stub({ SetTestQuestState: { json: { result: { result: "ASSET_RESULT_SUCCESS" }, fromState: "ACTIVE", toState: "COMPLETABLE" } } });
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabQuest);
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.questId), { target: { value: "q_main_01" } });
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.targetState), { target: { value: "COMPLETABLE" } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.setQuest }));
    await screen.findByText("ACTIVE → COMPLETABLE");
    expect(seen[0]?.body).toMatchObject({ characterId: CHAR, questId: "q_main_01", state: "COMPLETABLE" });
  });

  it("掉落抽样：按维度显示分布", async () => {
    stub({
      SampleLoot: {
        json: { monsterId: "m101", node: 2, deaths: 100, cells: [{ dimension: "GRADE", key: "BAO", count: "85" }], spiritStoneTotal: "900", configHash: "abc" },
      },
    });
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabLoot);
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.monsterId), { target: { value: "m101" } });
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.seedFrom), { target: { value: "1" } });
    fireEvent.change(screen.getByLabelText(ARENA_TEXT.count), { target: { value: "100" } });
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.sample }));
    const row = (await screen.findByText("BAO")).closest("tr");
    expect(row && within(row).getByText("85.00%")).not.toBeNull();
  });
});

describe("GM 测试页：改名", () => {
  const PLAN = {
    mode: "dry_run",
    plan_hash: "h1",
    entries: [{ account_id: "1", account_name: "bot_01", character_id: "9", old_name: "��", new_name: "tester9", online: false, status: "planned" }],
    counts: { listed: 1, planned: 1 },
  };

  it("先演练，执行带清单哈希；清单变化（409）提示重新演练", async () => {
    const seen = stub({
      RenameTestCharacters: [{ json: PLAN }, { status: 409, json: { code: "ERROR_CODE_CONFLICT", detail: "plan changed" } }],
    });
    render(<ArenaPage />);
    connect();
    tab(ARENA_TEXT.tabRename);
    expect((screen.getByRole("button", { name: ARENA_TEXT.execute }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.dryRun }));
    await screen.findByText("tester9");
    fireEvent.click(screen.getByRole("button", { name: ARENA_TEXT.execute }));
    expect((await screen.findByRole("alert")).textContent).toContain(ARENA_TEXT.planChanged);
    expect(seen[0]?.body).toEqual({ execute: false });
    expect(seen[1]?.body).toEqual({ execute: true, plan_hash: "h1" });
  });
});
