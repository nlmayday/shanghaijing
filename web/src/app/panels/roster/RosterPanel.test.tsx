// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ConfirmTakeoverResponseSchema,
  CreateCharacterResponseSchema,
  ListCharactersResponseSchema,
  LoginOutcome,
  LoginResponseSchema,
  SelectCharacterResponseSchema,
} from "../../../gen/shj/v1/account_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { t } from "../../../i18n";
import { createAccountStore, makeAccountError, type AccountClient, type CreateCharacterInput, type Result } from "../../../state/account";
import { createBufferedTelemetry } from "../../../telemetry/ui-events";
import RosterPanel, { type EnterOutcome } from "./RosterPanel";
import { character } from "./test-helpers";

afterEach(cleanup);

const PW = "pw-const";
const TAKEOVER_TOKEN = "takeover-const";
const fail = <T,>(code: ErrorCode, transport = false): Result<T> => ({ ok: false, error: makeAccountError(code, [], transport) });
const ok = <T,>(value: T): Result<T> => ({ ok: true, value });

interface Calls {
  readonly creates: { input: CreateCharacterInput; requestId: string | undefined }[];
  readonly selects: string[];
  readonly takeovers: { token: string; confirm: boolean }[];
}

interface Script {
  readonly outcome?: LoginOutcome;
  readonly characters?: ReturnType<typeof character>[];
  readonly create?: (n: number) => Promise<Result<ReturnType<typeof create<typeof CreateCharacterResponseSchema>>>>;
  readonly enter?: (n: number) => Promise<EnterOutcome>;
  readonly select?: (n: number) => Promise<Result<ReturnType<typeof create<typeof SelectCharacterResponseSchema>>>>;
}

const tick = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

async function setup(script: Script = {}) {
  const calls: Calls = { creates: [], selects: [], takeovers: [] };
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
    expect(screen.getAllByRole("button", { name: t("loc.ui.role.create_slot") })).toHaveLength(3);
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
    expect(await screen.findAllByRole("button", { name: t("loc.ui.role.create_slot") })).toHaveLength(4);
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
    await waitFor(() => expect(within(screen.getByTestId("role-card-c1")).getByRole("alert").textContent).toContain(t("loc.err.world_map_unavailable")));
    expect(calls.creates).toHaveLength(0);
    await press(within(screen.getByTestId("role-card-c1")).getByRole("button", { name: t("loc.ui.role.recover") }));
    expect(calls.selects).toEqual(["c1", "c1"]);
    expect(onEntered).toHaveBeenCalledTimes(2);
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
    await press(within(card).getByRole("button", { name: t("loc.ui.role.enter") }));
    await waitFor(() => expect(within(screen.getByTestId("role-card-new1")).getByRole("alert").textContent).toContain(t("loc.err.world_map_unavailable")));
    expect(onEntered).not.toHaveBeenCalled();
    await press(within(screen.getByTestId("role-card-new1")).getByRole("button", { name: t("loc.ui.role.recover") }));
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
