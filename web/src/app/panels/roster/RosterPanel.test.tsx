// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  CharacterDeleteViewSchema,
  CharacterLifecycleSchema,
  ConfirmTakeoverResponseSchema,
  CreateCharacterResponseSchema,
  DeleteCharacterResponseSchema,
  DeleteQuotaSchema,
  GetCharacterDeleteViewResponseSchema,
  ListCharacterLifecyclesResponseSchema,
  ListCharactersResponseSchema,
  LoginOutcome,
  LoginResponseSchema,
  RestoreCharacterResponseSchema,
  ReverifyIdentityResponseSchema,
  SelectCharacterResponseSchema,
} from "../../../gen/shj/v1/account_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { t } from "../../../i18n";
import { trd } from "../../../i18n/role-delete";
import { CharacterLifecycleState } from "../../../protocol/lifecycle-json";
import { createAccountStore, makeAccountError, type AccountClient, type CreateCharacterInput, type Result } from "../../../state/account";
import { createBufferedTelemetry } from "../../../telemetry/ui-events";
import RosterPanel, { type EnterOutcome } from "./RosterPanel";
import { character } from "./test-helpers";
import { writeWorldRecover } from "./world-recover";

afterEach(cleanup);

// 测试环境里没有资源包：图片加载器桩成“清单里没有”，免得去取相对地址的清单、打印 manifest-failed。
vi.mock("../../../assets/runtime", async (importOriginal) => {
  const actual = await importOriginal<Record<string, unknown>>();
  const missing = { status: "missing" } as const;
  const loader = { get: () => Promise.resolve(missing), peek: () => missing, subscribe: () => () => undefined };
  return { ...actual, getImageLoader: () => loader };
});

const PW = "pw-const";
const TAKEOVER_TOKEN = "takeover-const";
const fail = <T,>(code: ErrorCode, transport = false): Result<T> => ({ ok: false, error: makeAccountError(code, [], transport) });
const ok = <T,>(value: T): Result<T> => ({ ok: true, value });

interface Calls {
  readonly creates: { input: CreateCharacterInput; requestId: string | undefined }[];
  readonly selects: string[];
  readonly takeovers: { token: string; confirm: boolean }[];
  readonly deleteViews: string[];
  readonly reverifies: { password: string; characterId: string }[];
  readonly deletes: { characterId: string; confirmName: string; reverifyToken: string; requestId: string | undefined }[];
  readonly restores: string[];
  lifecycleLists: number;
}

type Reply<S extends Parameters<typeof create>[0]> = Result<ReturnType<typeof create<S>>>;

interface Script {
  readonly outcome?: LoginOutcome;
  readonly characters?: ReturnType<typeof character>[];
  readonly create?: (n: number) => Promise<Result<ReturnType<typeof create<typeof CreateCharacterResponseSchema>>>>;
  readonly enter?: (n: number) => Promise<EnterOutcome>;
  /** 回收期中的角色：ID → 到期时刻（毫秒）。 */
  readonly pending?: Readonly<Record<string, number>>;
  /** 返回 undefined 表示用默认的成功应答。 */
  readonly deleteView?: () => Promise<Reply<typeof GetCharacterDeleteViewResponseSchema> | undefined>;
  readonly reverify?: () => Promise<Reply<typeof ReverifyIdentityResponseSchema> | undefined>;
  readonly deleteResult?: (n: number) => Promise<Reply<typeof DeleteCharacterResponseSchema> | undefined>;
  readonly restoreResult?: () => Promise<Reply<typeof RestoreCharacterResponseSchema> | undefined>;
  readonly select?: (n: number) => Promise<Result<ReturnType<typeof create<typeof SelectCharacterResponseSchema>>>>;
}

const tick = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

async function setup(script: Script = {}) {
  const calls: Calls = { creates: [], selects: [], takeovers: [], deleteViews: [], reverifies: [], deletes: [], restores: [], lifecycleLists: 0 };
  let nDelete = 0;
  let nCreate = 0;
  let nSelect = 0;
  const client = {
    login: async () =>
      ok(
        create(LoginResponseSchema, {
          outcome: script.outcome ?? LoginOutcome.READY,
          accountId: "a1",
          sessionToken: "tok",
          sessionExpiresAtUnixMs: 9_000_000n,
          takeoverToken: TAKEOVER_TOKEN,
          takeoverExpiresAtUnixMs: 9_000_000n,
        }),
      ),
    listCharacters: async () =>
      ok(create(ListCharactersResponseSchema, { characters: script.characters ?? [], slotCount: 4, openClassIds: ["qmj"] })),
    listCharacterLifecycles: async () => {
      calls.lifecycleLists += 1;
      return ok(
        create(ListCharacterLifecyclesResponseSchema, {
          lifecycles: Object.entries(script.pending ?? {}).map(([id, at]) =>
            create(CharacterLifecycleSchema, { characterId: id, state: CharacterLifecycleState.PENDING_DELETE, purgeAtUnixMs: BigInt(at) }),
          ),
        }),
      );
    },
    getDeleteView: async (id: string) => {
      calls.deleteViews.push(id);
      await tick();
      return (
        (await script.deleteView?.()) ??
        ok(
          create(GetCharacterDeleteViewResponseSchema, {
            view: create(CharacterDeleteViewSchema, {
              characterId: id,
              name: "甲",
              recycleDays: 7,
              quota: create(DeleteQuotaSchema, { used: 1, limit: 3, windowDays: 30 }),
            }),
          }),
        )
      );
    },
    reverifyIdentity: async (password: string, characterId: string) => {
      calls.reverifies.push({ password, characterId });
      await tick();
      return (await script.reverify?.()) ?? ok(create(ReverifyIdentityResponseSchema, { reverifyToken: "rv-const", expiresAtUnixMs: 9_000_000n }));
    },
    deleteCharacter: async (input: { characterId: string; confirmName: string; reverifyToken: string }, requestId?: string) => {
      calls.deletes.push({ ...input, requestId });
      nDelete += 1;
      await tick();
      return (
        (await script.deleteResult?.(nDelete)) ??
        ok(
          create(DeleteCharacterResponseSchema, {
            lifecycle: create(CharacterLifecycleSchema, {
              characterId: input.characterId,
              state: CharacterLifecycleState.PENDING_DELETE,
              purgeAtUnixMs: 5n + 7n * 86_400_000n,
            }),
          }),
        )
      );
    },
    restoreCharacter: async (characterId: string) => {
      calls.restores.push(characterId);
      await tick();
      return (
        (await script.restoreResult?.()) ??
        ok(create(RestoreCharacterResponseSchema, { lifecycle: create(CharacterLifecycleSchema, { characterId, state: CharacterLifecycleState.ACTIVE }) }))
      );
    },
    createCharacter: async (input: CreateCharacterInput, requestId?: string) => {
      calls.creates.push({ input, requestId });
      nCreate += 1;
      await tick();
      return (
        (await script.create?.(nCreate)) ??
        ok(create(CreateCharacterResponseSchema, { character: character({ id: "new1", name: input.name }) }))
      );
    },
    selectCharacter: async (id: string) => {
      calls.selects.push(id);
      nSelect += 1;
      await tick();
      return (
        (await script.select?.(nSelect)) ??
        ok(create(SelectCharacterResponseSchema, { connectionTicket: "ticket-const", ticketExpiresAtUnixMs: 9_000_000n, gatewayPath: "/ws" }))
      );
    },
    confirmTakeover: async (token: string, confirm: boolean) => {
      calls.takeovers.push({ token, confirm });
      await tick();
      return ok(create(ConfirmTakeoverResponseSchema, confirm ? { sessionToken: "tok2", sessionExpiresAtUnixMs: 9_000_000n } : {}));
    },
  } as unknown as AccountClient;
  let n = 0;
  const store = createAccountStore({ client, now: () => 1000, newRequestId: () => `req-${(n += 1)}` });
  await store.login("alice", PW);
  const telemetry = createBufferedTelemetry();
  let nEnter = 0;
  const onEntered = vi.fn(async (): Promise<EnterOutcome> => (script.enter ? script.enter((nEnter += 1)) : { ok: true }));
  render(<RosterPanel store={store} telemetry={telemetry} now={() => 5} onEnterWorld={onEntered} />);
  return { store, calls, telemetry, onEntered };
}

/** 先让点击引起的“进行中”渲染出来，再等请求结束：与浏览器里的渲染顺序一致。 */
async function press(el: HTMLElement): Promise<void> {
  act(() => {
    fireEvent.click(el);
  });
  await act(async () => {
    await tick();
    await tick();
  });
}

const typeName = (v: string): void => {
  fireEvent.change(screen.getByLabelText(t("loc.ui.role.name_label")), { target: { value: v } });
};

describe("角色选择：拉取与显示", () => {
  it("登录后拉取角色并显示卡片与空槽", async () => {
    await setup({ characters: [character()] });
    expect(await screen.findByTestId("role-card-c1")).toBeTruthy();
    expect(screen.getAllByRole("button", { name: t("loc.ui.role.create_slot") })).toHaveLength(1);
  });
});

describe("创建角色流程（试玩清单第 3、4 步）", () => {
  it("进入创建页发一次 character.creation.started；创建成功回到选角并显示角色卡", async () => {
    const { calls, telemetry } = await setup();
    fireEvent.click((await screen.findAllByRole("button", { name: t("loc.ui.role.create_slot") }))[0] as HTMLElement);
    const started = telemetry.recent().filter((e) => e.name === "character.creation.started");
    expect(started).toHaveLength(1);
    expect(started[0]).toMatchObject({ entry: "roster", platform: "web" });
    typeName("寒露");
    await press(screen.getByRole("button", { name: t("loc.ui.role.create_submit") }));
    const card = await screen.findByTestId("role-card-new1");
    expect(within(card).getByText("寒露")).toBeTruthy();
    expect(within(card).getByText("炼气初期")).toBeTruthy();
    expect(calls.creates).toHaveLength(1);
    expect(calls.creates[0]?.input).toMatchObject({ name: "寒露", classId: "qmj" });
  });

  it("1 个字：先看到即时提示；服务端返回长度不合法后显示服务端文案，仍停在创建页", async () => {
    await setup({ create: async () => fail(ErrorCode.CHARACTER_NAME_LENGTH) });
    fireEvent.click((await screen.findAllByRole("button", { name: t("loc.ui.role.create_slot") }))[0] as HTMLElement);
    typeName("甲");
    fireEvent.blur(screen.getByLabelText(t("loc.ui.role.name_label")));
    expect(screen.getByRole("alert").textContent).toBe("角色名只能使用 2–8 个汉字");
    await press(screen.getByRole("button", { name: t("loc.ui.role.create_submit") }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain(t("loc.err.character_name_length")));
    expect(screen.queryByTestId("role-card-new1")).toBeNull();
  });

  it("名称重复：显示对应文案", async () => {
    await setup({ create: async () => fail(ErrorCode.CHARACTER_NAME_TAKEN) });
    fireEvent.click((await screen.findAllByRole("button", { name: t("loc.ui.role.create_slot") }))[0] as HTMLElement);
    typeName("寒露");
    await press(screen.getByRole("button", { name: t("loc.ui.role.create_submit") }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain(t("loc.err.character_name_taken")));
  });

  it("断网失败后重试沿用同一个 request_id，不会创建第二个角色", async () => {
    const { calls } = await setup({ create: async (n) => (n === 1 ? fail(ErrorCode.UNAVAILABLE, true) : ok(create(CreateCharacterResponseSchema, { character: character({ id: "new1", name: "寒露" }) }))) });
    fireEvent.click((await screen.findAllByRole("button", { name: t("loc.ui.role.create_slot") }))[0] as HTMLElement);
    typeName("寒露");
    for (let i = 0; i < 2; i += 1) {
      await press(screen.getByRole("button", { name: t("loc.ui.role.create_submit") }));
    }
    expect(calls.creates).toHaveLength(2);
    expect(calls.creates[1]?.requestId).toBe(calls.creates[0]?.requestId);
    expect(calls.creates[0]?.requestId).toBeTruthy();
  });

  it("返回：回到选角，不发创建请求", async () => {
    const { calls } = await setup();
    fireEvent.click((await screen.findAllByRole("button", { name: t("loc.ui.role.create_slot") }))[0] as HTMLElement);
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.create_back") }));
    expect(await screen.findAllByRole("button", { name: t("loc.ui.role.create_slot") })).toHaveLength(1);
    expect(calls.creates).toHaveLength(0);
  });
});

describe("进入世界与恢复入口", () => {
  it("进入成功：换到连接票据并通知上层", async () => {
    const { calls, store, onEntered } = await setup({ characters: [character()] });
    await press(await screen.findByRole("button", { name: t("loc.ui.role.enter") }));
    expect(calls.selects).toEqual(["c1"]);
    expect(store.get().pendingTicket?.ticket).toBe("ticket-const");
    expect(onEntered).toHaveBeenCalledWith("c1");
    expect(onEntered).toHaveBeenCalledTimes(1);
  });

  it("换到票据后连接或进入世界失败：回到选角，显示该错误的文案和恢复入口，不重复建角；点恢复重新换票据再试", async () => {
    const { calls, onEntered } = await setup({
      characters: [character()],
      enter: async (n) => (n === 1 ? { ok: false, copyKey: "loc.err.world_map_unavailable" } : { ok: true }),
    });
    await press(await screen.findByRole("button", { name: t("loc.ui.role.enter") }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain(t("loc.err.world_map_unavailable")));
    expect(calls.creates).toHaveLength(0);
    await press(screen.getByRole("button", { name: t("loc.ui.role.recover") }));
    expect(calls.selects).toEqual(["c1", "c1"]);
    expect(onEntered).toHaveBeenCalledTimes(2);
  });

  // P2-C14：世界页换图时新图加载失败，回到选角页：选中该角色，写出“地图加载失败”与恢复入口；点恢复重新进入；记录只用一次。
  it("跨图加载失败回到选角：选中该角色、显示失败说明与恢复入口，点恢复重新进入；刷新后不再显示", async () => {
    writeWorldRecover(window.sessionStorage, { characterId: "c2", mapId: "w02" });
    const { onEntered } = await setup({ characters: [character(), character({ id: "c2", name: "白露" })] });
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain(t("loc.ui.role.recover_map_load")));
    await press(screen.getByRole("button", { name: t("loc.ui.role.recover") }));
    expect(onEntered).toHaveBeenCalledWith("c2");
    expect(window.sessionStorage.getItem("shj.world.recover")).toBeNull();
  });

  it("连接与进入世界期间进入按钮保持等待状态，不能重复提交", async () => {
    let release: (o: EnterOutcome) => void = () => undefined;
    const { onEntered } = await setup({ characters: [character()], enter: () => new Promise<EnterOutcome>((r) => (release = r)) });
    fireEvent.click(await screen.findByRole("button", { name: t("loc.ui.role.enter") }));
    await tick();
    expect(onEntered).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.enter") }));
    await tick();
    expect(onEntered).toHaveBeenCalledTimes(1);
    await act(async () => {
      release({ ok: true });
      await tick();
    });
  });

  it("创建成功但进入地图失败：回到选角，显示恢复入口；点恢复只重试进入，不再创建", async () => {
    const { calls, onEntered } = await setup({ select: async (n) => (n === 1 ? fail(ErrorCode.WORLD_MAP_UNAVAILABLE) : ok(create(SelectCharacterResponseSchema, { connectionTicket: "t2", ticketExpiresAtUnixMs: 9_000_000n, gatewayPath: "/ws" }))) });
    fireEvent.click((await screen.findAllByRole("button", { name: t("loc.ui.role.create_slot") }))[0] as HTMLElement);
    typeName("寒露");
    await press(screen.getByRole("button", { name: t("loc.ui.role.create_submit") }));
    const card = await screen.findByTestId("role-card-new1");
    expect(card).toBeTruthy();
    await press(screen.getByRole("button", { name: t("loc.ui.role.enter") }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain(t("loc.err.world_map_unavailable")));
    expect(onEntered).not.toHaveBeenCalled();
    await press(screen.getByRole("button", { name: t("loc.ui.role.recover") }));
    expect(calls.selects).toEqual(["new1", "new1"]);
    expect(calls.creates).toHaveLength(1);
    expect(onEntered).toHaveBeenCalledTimes(1);
  });
});

describe("顶号确认（试玩清单第 16 步）", () => {
  it("需要顶号时显示确认框；确认后用 takeover_token 提交并进入选角", async () => {
    const { calls, store } = await setup({ outcome: LoginOutcome.TAKEOVER_REQUIRED, characters: [character()] });
    expect(screen.getByRole("dialog", { name: t("loc.ui.takeover.title") })).toBeTruthy();
    await press(screen.getByRole("button", { name: t("loc.ui.takeover.confirm") }));
    expect(calls.takeovers).toEqual([{ token: TAKEOVER_TOKEN, confirm: true }]);
    expect(store.get().session.status).toBe("authenticated");
    expect(await screen.findByTestId("role-card-c1")).toBeTruthy();
  });

  it("取消：提交 confirm=false，会话回到匿名", async () => {
    const { calls, store } = await setup({ outcome: LoginOutcome.TAKEOVER_REQUIRED });
    await press(screen.getByRole("button", { name: t("loc.ui.common.cancel") }));
    expect(calls.takeovers).toEqual([{ token: TAKEOVER_TOKEN, confirm: false }]);
    expect(store.get().session.status).toBe("anonymous");
  });

  it("确认等待期间连点只提交一次", async () => {
    const { calls } = await setup({ outcome: LoginOutcome.TAKEOVER_REQUIRED });
    const button = screen.getByRole("button", { name: t("loc.ui.takeover.confirm") });
    await act(async () => {
      fireEvent.click(button);
      fireEvent.click(button);
      await tick();
      await tick();
    });
    expect(calls.takeovers).toHaveLength(1);
  });
});

const DAY_MS = 86_400_000;

describe("角色删除与恢复（P2-B16 客户端）", () => {
  const dialog = (): HTMLElement => screen.getByRole("dialog");
  const nameBox = (): HTMLElement => within(dialog()).getByRole("textbox");
  const pwBox = (): HTMLElement => within(dialog()).getByLabelText(trd("loc.ui.role_del.password_label"));
  const confirm = (): HTMLElement => within(dialog()).getByRole("button", { name: trd("loc.ui.role_del.ok") });

  async function openDelete(script: Script = {}) {
    const h = await setup({ characters: [character({ id: "c1", name: "甲" })], ...script });
    await screen.findByTestId("role-card-c1");
    await press(screen.getByRole("button", { name: trd("loc.ui.role_del.open") }));
    // 删除说明按需加载后才到：等名字框（读取成功）或“重新读取”（读取失败）出现再往下走。
    await waitFor(() => {
      const d = within(dialog());
      expect(d.queryByRole("textbox") ?? d.queryByRole("button", { name: trd("loc.ui.role_del.retry") })).not.toBeNull();
    });
    return h;
  }

  async function fillAndConfirm(name = "甲", pw = "pw-typed"): Promise<void> {
    fireEvent.change(nameBox(), { target: { value: name } });
    fireEvent.change(pwBox(), { target: { value: pw } });
    await press(confirm());
  }

  it("回收期中的角色：显示回收期与剩余时间，不能进入，不提供删除；列表与生命周期都请求了", async () => {
    const { calls } = await setup({ characters: [character({ id: "c1", name: "甲" })], pending: { c1: 5 + 3 * DAY_MS } });
    const card = await screen.findByTestId("role-card-c1");
    expect(within(card).getByTestId("role-recycle-c1").textContent).toContain(trd("loc.ui.role_del.left", { days: 3, hours: 0, minutes: 0 }));
    expect(screen.getByRole("button", { name: t("loc.ui.role.enter") }).getAttribute("aria-disabled")).toBe("true");
    expect(screen.queryByRole("button", { name: trd("loc.ui.role_del.open") })).toBeNull();
    expect(calls.lifecycleLists).toBe(1);
  });

  it("恢复：点恢复发请求，成功后角色回到正常，可再次进入", async () => {
    const { calls } = await setup({ characters: [character({ id: "c1", name: "甲" })], pending: { c1: 5 + DAY_MS } });
    await screen.findByTestId("role-recycle-c1");
    await press(screen.getByRole("button", { name: trd("loc.ui.role_del.restore") }));
    // 删除与恢复按需加载（不进登录会话分包），请求在加载完后才发。
    await waitFor(() => expect(calls.restores).toEqual(["c1"]));
    await waitFor(() => expect(screen.queryByTestId("role-recycle-c1")).toBeNull());
    expect(screen.getByRole("button", { name: t("loc.ui.role.enter") }).getAttribute("aria-disabled")).not.toBe("true");
  });

  it("恢复失败（没有空槽）：显示服务端错误码对应的文案，仍在回收期", async () => {
    await setup({
      characters: [character({ id: "c1", name: "甲" })],
      pending: { c1: 5 + DAY_MS },
      restoreResult: async () => fail(ErrorCode.CHARACTER_RESTORE_NO_SLOT),
    });
    await screen.findByTestId("role-recycle-c1");
    await press(screen.getByRole("button", { name: trd("loc.ui.role_del.restore") }));
    expect((await screen.findByTestId("role-recycle-c1")).textContent).toContain(t("loc.err.character_restore_no_slot"));
  });

  it("删除框里先填角色名、后填密码（名字框在密码框之前）", async () => {
    await openDelete();
    const order = nameBox().compareDocumentPosition(pwBox());
    expect(order & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("删除：先读删除说明，输入角色名与密码，换令牌后带令牌提交；成功后角色进入回收期", async () => {
    const { calls } = await openDelete();
    expect(calls.deleteViews).toEqual(["c1"]);
    expect(within(dialog()).getByText(trd("loc.ui.role_del.quota", { days: 30, limit: 3, used: 1 }))).toBeTruthy();
    await fillAndConfirm();
    expect(calls.reverifies).toEqual([{ password: "pw-typed", characterId: "c1" }]);
    expect(calls.deletes).toHaveLength(1);
    expect(calls.deletes[0]).toMatchObject({ characterId: "c1", confirmName: "甲", reverifyToken: "rv-const" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByTestId("role-recycle-c1")).toBeTruthy();
  });

  it("令牌过期被拒：对话框留着，显示再次验证的文案，密码清空，再次输入后重新换令牌提交", async () => {
    const { calls } = await openDelete({ deleteResult: async (n) => (n === 1 ? fail(ErrorCode.AUTH_REVERIFY_REQUIRED) : undefined) });
    await fillAndConfirm();
    expect((await within(dialog()).findByRole("alert")).textContent).toContain(t("loc.err.auth_reverify_required"));
    expect((pwBox() as HTMLInputElement).value).toBe("");
    fireEvent.change(pwBox(), { target: { value: "pw-again" } });
    await press(confirm());
    expect(calls.reverifies.map((r) => r.password)).toEqual(["pw-typed", "pw-again"]);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("密码错误：显示口令错误文案，不发删除请求", async () => {
    const { calls } = await openDelete({ reverify: async () => fail(ErrorCode.AUTH_INVALID_CREDENTIALS) });
    await fillAndConfirm();
    expect(within(dialog()).getByRole("alert").textContent).toContain(t("loc.err.auth_invalid_credentials"));
    expect(calls.deletes).toEqual([]);
  });

  it("删除说明读取失败：对话框显示错误，可重新读取；取消关闭", async () => {
    let n = 0;
    const { calls } = await openDelete({ deleteView: async () => ((n += 1) === 1 ? fail(ErrorCode.UNAVAILABLE) : undefined) });
    expect(within(dialog()).getByRole("alert").textContent).toContain(t("loc.err.unavailable"));
    await press(within(dialog()).getByRole("button", { name: trd("loc.ui.role_del.retry") }));
    expect(calls.deleteViews).toEqual(["c1", "c1"]);
    expect(within(dialog()).getByRole("button", { name: trd("loc.ui.role_del.ok") })).toBeTruthy();
    fireEvent.click(within(dialog()).getByRole("button", { name: t("loc.ui.common.cancel") }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("选中回收期角色时服务端仍回 CHARACTER_PENDING_DELETE：显示它的文案并刷新生命周期", async () => {
    const h = await setup({ characters: [character({ id: "c1", name: "甲" })], select: async () => fail(ErrorCode.CHARACTER_PENDING_DELETE) });
    await screen.findByTestId("role-card-c1");
    await press(screen.getByRole("button", { name: t("loc.ui.role.enter") }));
    expect(await screen.findByText(t("loc.err.character_pending_delete"))).toBeTruthy();
    await waitFor(() => expect(h.calls.lifecycleLists).toBe(2));
  });
});
