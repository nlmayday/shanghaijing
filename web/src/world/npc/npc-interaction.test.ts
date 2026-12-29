// 点 NPC 打开服务菜单的交互状态机（P2-C14）：发 NpcServiceOpen、收菜单或错误、距离不够时走过去再发一次。
// 不含 React 与 PixiJS；距离由服务端判定，这里只按回复走。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EnvelopeSchema } from "../../gen/shj/v1/common_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import { NpcServiceEntrySchema, NpcServiceMenuSchema } from "../../gen/shj/v1/world_npc_pb";
import type { PositionMm } from "../../state/world/types";
import { approachPoint, createNpcInteraction, npcMenuShown, type NpcDownlink, type NpcPhase } from "./npc-interaction";

const NPC = 42n;
const OTHER_NPC = 43n;
const NPC_AT: PositionMm = { xMm: 26000, yMm: 25000 };

function menuMessage(requestId: string, npcEntityId = NPC): NpcDownlink {
  const menu = create(NpcServiceMenuSchema, { npcEntityId, npcId: "npc_fx_merchant", services: [] });
  return { requestId, envelope: create(EnvelopeSchema, { requestId, payload: { case: "npcServiceMenu", value: menu } }) };
}

function errorMessage(requestId: string, code: ErrorCode): NpcDownlink {
  return { requestId, envelope: create(EnvelopeSchema, { requestId, payload: { case: "error", value: create(ErrorReplySchema, { code }) } }) };
}

const TIMEOUT_MS = 5000;

function setup(opts: { reachable?: boolean; settleMs?: number; self?: () => PositionMm; stopShortMm?: number; marginMm?: number } = {}) {
  let clock = 0;
  const sent: bigint[] = [];
  const walks: PositionMm[] = [];
  const phases: NpcPhase[] = [];
  const visible = new Map<bigint, PositionMm>([
    [NPC, NPC_AT],
    [OTHER_NPC, { xMm: 40000, yMm: 25000 }],
  ]);
  let alive = true;
  const npc = createNpcInteraction({
    send: (id) => {
      sent.push(id);
      return `req-${sent.length}`;
    },
    walkTo: (p) => {
      walks.push(p);
      return opts.reachable ?? true;
    },
    positionOf: (id) => visible.get(id) ?? null,
    selfAlive: () => alive,
    onChange: (p) => phases.push(p),
    now: () => clock,
    openTimeoutMs: TIMEOUT_MS,
    ...(opts.settleMs === undefined ? {} : { settleMs: opts.settleMs }),
    ...(opts.self === undefined ? {} : { selfPosition: opts.self, stopShortMm: opts.stopShortMm ?? 1500 }),
    ...(opts.marginMm === undefined ? {} : { rangeMarginMm: opts.marginMm }),
  });
  const advance = (ms: number): void => {
    clock += ms;
  };
  const kill = (): void => {
    alive = false;
  };
  return { npc, sent, walks, phases, visible, kill, advance };
}

describe("点 NPC：发打开请求", () => {
  it("点 NPC 发一次 NpcServiceOpen，带该 NPC 的实体 ID", () => {
    const { npc, sent } = setup();
    npc.click(NPC);
    expect(sent).toEqual([NPC]);
    expect(npc.state()).toMatchObject({ kind: "opening", npcId: NPC, requestId: "req-1", attempt: 1 });
  });

  it("请求在途时重复点同一个 NPC 不重复发送", () => {
    const { npc, sent } = setup();
    npc.click(NPC);
    npc.click(NPC);
    npc.click(NPC);
    expect(sent).toEqual([NPC]);
  });

  it("看不见的实体不发请求", () => {
    const { npc, sent } = setup();
    npc.click(99n);
    expect(sent).toEqual([]);
    expect(npc.state().kind).toBe("idle");
  });

  it("收到同一请求 ID 的菜单：进入菜单状态；第一次请求时面板不显示加载（免得走过去前闪一下）", () => {
    const { npc } = setup();
    npc.click(NPC);
    expect(npc.state()).toMatchObject({ kind: "opening", shown: false });
    npc.receive(menuMessage("req-1"));
    const s = npc.state();
    expect(s.kind).toBe("menu");
    if (s.kind === "menu") expect(s.menu.npcId).toBe("npc_fx_merchant");
  });

  it("别的请求 ID 的回复不理会", () => {
    const { npc } = setup();
    npc.click(NPC);
    npc.receive(menuMessage("req-9"));
    npc.receive(errorMessage("req-9", ErrorCode.WORLD_IN_COMBAT));
    expect(npc.state().kind).toBe("opening");
  });

  it("菜单已开：再点同一个 NPC 重新取一次菜单，面板保持显示（加载中）", () => {
    const { npc, sent } = setup();
    npc.click(NPC);
    npc.receive(menuMessage("req-1"));
    npc.click(NPC);
    expect(sent).toEqual([NPC, NPC]);
    expect(npc.state()).toMatchObject({ kind: "opening", requestId: "req-2", shown: true });
  });
});

describe("距离不够（WORLD_NPC_OUT_OF_RANGE）：走过去再发一次", () => {
  it("回 1060 时朝 NPC 的位置走（点地移动同一条路），不发第二次请求", () => {
    const { npc, sent, walks } = setup();
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    expect(walks).toEqual([NPC_AT]);
    expect(sent).toEqual([NPC]);
    expect(npc.state()).toEqual({ kind: "walking", npcId: NPC });
  });

  it("走到了（或停下）再发一次；成功显示菜单", () => {
    const { npc, sent } = setup();
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    npc.walkEnded();
    expect(sent).toEqual([NPC, NPC]);
    expect(npc.state()).toMatchObject({ kind: "opening", attempt: 2, shown: true });
    npc.receive(menuMessage("req-2"));
    expect(npc.state().kind).toBe("menu");
  });

  // 后端 2026-12-29：服务端按自己的位置严格判距离，移动中服务端位置略慢于本地预测，走到刚好够得着时可能差几厘米；
  // 第二次仍是 1060 时再往前走一次、再发最后一次，第三次仍是 1060 才显示错误。
  it("第二次仍是 1060：再走一次、再发第三次；第三次仍是 1060 才显示错误，之后不再走、不再发", () => {
    const { npc, sent, walks } = setup();
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    npc.walkEnded();
    npc.receive(errorMessage("req-2", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    expect(npc.state()).toMatchObject({ kind: "walking", npcId: NPC });
    expect(walks).toHaveLength(2);
    npc.walkEnded();
    expect(npc.state()).toMatchObject({ kind: "opening", attempt: 3, shown: true });
    npc.receive(errorMessage("req-3", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    expect(npc.state()).toEqual({ kind: "error", npcId: NPC, code: ErrorCode.WORLD_NPC_OUT_OF_RANGE });
    npc.walkEnded();
    expect(sent).toHaveLength(3);
    expect(walks).toHaveLength(2);
  });

  it("走路结束后等 settleMs 再发（等服务端位置跟上），等待中不显示面板", () => {
    const { npc, sent, advance } = setup({ settleMs: 300 });
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    npc.walkEnded();
    expect(sent).toHaveLength(1);
    expect(npcMenuShown(npc.state())).toBe(false);
    advance(299);
    npc.tick();
    expect(sent).toHaveLength(1);
    advance(1);
    npc.tick();
    expect(sent).toHaveLength(2);
    expect(npc.state()).toMatchObject({ kind: "opening", attempt: 2, shown: true });
  });

  it("等待中手动移动：取消，之后不再发", () => {
    const { npc, sent, advance } = setup({ settleMs: 300 });
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    npc.walkEnded();
    npc.cancel();
    advance(1000);
    npc.tick();
    expect(sent).toHaveLength(1);
    expect(npc.state().kind).toBe("idle");
  });

  it("走不过去（寻路失败）：立即再发一次，由服务端回结果", () => {
    const { npc, sent } = setup({ reachable: false });
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    expect(sent).toEqual([NPC, NPC]);
    expect(npc.state()).toMatchObject({ kind: "opening", attempt: 2 });
  });

  it("走路途中再点同一个 NPC：重新走，不发请求", () => {
    const { npc, sent, walks } = setup();
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    npc.click(NPC);
    expect(sent).toEqual([NPC]);
    expect(walks).toHaveLength(2);
    expect(npc.state().kind).toBe("walking");
  });

  it("没在走时收到“走路结束”不发请求", () => {
    const { npc, sent } = setup();
    npc.walkEnded();
    npc.click(NPC);
    npc.walkEnded();
    expect(sent).toEqual([NPC]);
  });
});

describe("其他错误：显示该错误码的文案", () => {
  it.each([ErrorCode.WORLD_TARGET_NOT_FOUND, ErrorCode.WORLD_IN_COMBAT, ErrorCode.WORLD_ENTITY_DEAD, ErrorCode.WORLD_CHANNELING, ErrorCode.ASSET_PENDING])("错误码 %i 直接进入错误状态，不走路", (code) => {
    const { npc, walks } = setup();
    npc.click(NPC);
    npc.receive(errorMessage("req-1", code));
    expect(npc.state()).toEqual({ kind: "error", npcId: NPC, code });
    expect(walks).toEqual([]);
  });

  it("错误状态下再点同一个 NPC 可重新打开", () => {
    const { npc, sent } = setup();
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_IN_COMBAT));
    npc.click(NPC);
    expect(sent).toEqual([NPC, NPC]);
  });
});

describe("取消", () => {
  it("手动移动或点别处：取消在途的打开与走路，之后迟到的回复不理会", () => {
    const { npc } = setup();
    npc.click(NPC);
    npc.cancel();
    expect(npc.state().kind).toBe("idle");
    npc.receive(menuMessage("req-1"));
    expect(npc.state().kind).toBe("idle");
  });

  it("走路途中手动移动：取消，走路结束后也不再发请求", () => {
    const { npc, sent } = setup();
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    npc.cancel();
    npc.walkEnded();
    expect(sent).toEqual([NPC]);
    expect(npc.state().kind).toBe("idle");
  });

  it("手动移动不关已显示的菜单（菜单是窗口，由玩家关）", () => {
    const { npc } = setup();
    npc.click(NPC);
    npc.receive(menuMessage("req-1"));
    npc.cancel();
    expect(npc.state().kind).toBe("menu");
  });

  it("点另一个 NPC：换成对它发请求", () => {
    const { npc, sent } = setup();
    npc.click(NPC);
    npc.click(OTHER_NPC);
    expect(sent).toEqual([NPC, OTHER_NPC]);
    npc.receive(menuMessage("req-1"));
    expect(npc.state()).toMatchObject({ kind: "opening", npcId: OTHER_NPC });
  });

  it("NPC 离开可见范围：在途、走路、菜单一律结束", () => {
    for (const prepare of [
      (n: ReturnType<typeof setup>["npc"]) => n.click(NPC),
      (n: ReturnType<typeof setup>["npc"]) => {
        n.click(NPC);
        n.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
      },
      (n: ReturnType<typeof setup>["npc"]) => {
        n.click(NPC);
        n.receive(menuMessage("req-1"));
      },
    ]) {
      const { npc, visible } = setup();
      prepare(npc);
      npc.tick();
      expect(npc.state().kind).not.toBe("idle");
      visible.delete(NPC);
      npc.tick();
      expect(npc.state().kind).toBe("idle");
    }
  });

  it("自己倒下：菜单关闭", () => {
    const { npc, kill } = setup();
    npc.click(NPC);
    npc.receive(menuMessage("req-1"));
    kill();
    npc.tick();
    expect(npc.state().kind).toBe("idle");
  });

  it("关掉面板（dismiss）：回到空闲；状态变化都通知", () => {
    const { npc, phases } = setup();
    npc.click(NPC);
    npc.receive(menuMessage("req-1"));
    npc.dismiss();
    expect(npc.state().kind).toBe("idle");
    expect(phases.map((p) => p.kind)).toEqual(["opening", "menu", "idle"]);
  });
});

describe("面板何时显示", () => {
  it("第一次请求在途与走路时不显示；走过去后的再发（加载中）、菜单、错误显示", () => {
    const { npc } = setup();
    const shown: boolean[] = [];
    npc.click(NPC);
    shown.push(npcMenuShown(npc.state()));
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    shown.push(npcMenuShown(npc.state()));
    npc.walkEnded();
    shown.push(npcMenuShown(npc.state()));
    npc.receive(menuMessage("req-2"));
    shown.push(npcMenuShown(npc.state()));
    npc.dismiss();
    shown.push(npcMenuShown(npc.state()));
    expect(shown).toEqual([false, false, true, true, false]);
  });
});

describe("打开请求没有回复：超时转错误，可重试", () => {
  it("超过 openTimeoutMs 没收到菜单或错误码：显示错误（UNSPECIFIED，文案为没有回应）", () => {
    const { npc, advance } = setup();
    npc.click(NPC);
    advance(TIMEOUT_MS - 1);
    npc.tick();
    expect(npc.state().kind).toBe("opening");
    advance(1);
    npc.tick();
    expect(npc.state()).toEqual({ kind: "error", npcId: NPC, code: ErrorCode.UNSPECIFIED });
    expect(npcMenuShown(npc.state())).toBe(true);
  });

  it("超时之后迟到的回复不再改状态", () => {
    const { npc, advance } = setup();
    npc.click(NPC);
    advance(TIMEOUT_MS);
    npc.tick();
    npc.receive(menuMessage("req-1"));
    expect(npc.state().kind).toBe("error");
  });

  it("走过去后的再发也按自己的发送时间计时", () => {
    const { npc, advance } = setup();
    npc.click(NPC);
    advance(TIMEOUT_MS - 100);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    advance(10_000);
    npc.tick();
    expect(npc.state().kind).toBe("walking");
    npc.walkEnded();
    advance(TIMEOUT_MS - 1);
    npc.tick();
    expect(npc.state()).toMatchObject({ kind: "opening", attempt: 2 });
    advance(1);
    npc.tick();
    expect(npc.state()).toMatchObject({ kind: "error", code: ErrorCode.UNSPECIFIED });
  });

  it("重试（再点）重新发请求并重新计时", () => {
    const { npc, sent, advance } = setup();
    npc.click(NPC);
    advance(TIMEOUT_MS);
    npc.tick();
    npc.click(NPC);
    expect(sent).toHaveLength(2);
    advance(TIMEOUT_MS - 1);
    npc.tick();
    expect(npc.state()).toMatchObject({ kind: "opening", requestId: "req-2" });
  });
});

// 走向 NPC 停在跟前（前端 2026-12-26：原来走到 NPC 正中，人物与 NPC 叠在一起，之后点不到 NPC）。
describe("approachPoint", () => {
  it("沿自己到 NPC 的连线，停在离 NPC 指定距离处（取整毫米）", () => {
    expect(approachPoint({ xMm: 0, yMm: 0 }, { xMm: 10_000, yMm: 0 }, 1500)).toEqual({ xMm: 8500, yMm: 0 });
    expect(approachPoint({ xMm: 0, yMm: 0 }, { xMm: 3000, yMm: 4000 }, 1500)).toEqual({ xMm: 2100, yMm: 2800 });
  });

  it("已经在停步距离以内：不用走，返回 null", () => {
    expect(approachPoint({ xMm: 0, yMm: 0 }, { xMm: 1000, yMm: 0 }, 1500)).toBeNull();
  });
});

describe("走向 NPC：知道自己位置时停在跟前", () => {
  it("超出范围被拒后，走向的是停步点而不是 NPC 脚下", () => {
    const walks: PositionMm[] = [];
    let req = "";
    const npc = createNpcInteraction({
      send: () => (req = "r1"),
      walkTo: (p) => (walks.push(p), true),
      positionOf: () => ({ xMm: 10_000, yMm: 0 }),
      selfPosition: () => ({ xMm: 0, yMm: 0 }),
      stopShortMm: 1500,
      selfAlive: () => true,
      onChange: () => undefined,
      now: () => 0,
      openTimeoutMs: 1000,
    });
    npc.click(NPC);
    npc.receive({ requestId: req, envelope: { payload: { case: "error", value: create(ErrorReplySchema, { code: ErrorCode.WORLD_NPC_OUT_OF_RANGE }) } } as NpcDownlink["envelope"] });
    expect(walks).toEqual([{ xMm: 8500, yMm: 0 }]);
  });
});

// 总指挥 2026-12-29：走过去停在服务距离减余量处，到了就发，不让玩家感觉到延迟；等待与重试只兜底（走路中途停下没走到）。
describe("走向 NPC：停在服务距离以内，到了立刻发", () => {
  const menuWith = (requestId: string, distanceMm: number): NpcDownlink => {
    const services = [create(NpcServiceEntrySchema, { serviceId: "s1", distanceMm })];
    const menu = create(NpcServiceMenuSchema, { npcEntityId: NPC, npcId: "npc_fx_merchant", services });
    return { requestId, envelope: create(EnvelopeSchema, { requestId, payload: { case: "npcServiceMenu", value: menu } }) };
  };

  it("走到停步点就立刻发，不等 settleMs", () => {
    let self: PositionMm = { xMm: 0, yMm: 25000 };
    const { npc, sent, walks } = setup({ settleMs: 300, self: () => self });
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    self = walks[0] ?? self;
    npc.walkEnded();
    expect(sent).toHaveLength(2);
    expect(npc.state()).toMatchObject({ kind: "opening", attempt: 2 });
  });

  it("走路中途停下（没走到停步点）：兜底，等 settleMs 再发", () => {
    const self: PositionMm = { xMm: 0, yMm: 25000 };
    const { npc, sent, advance } = setup({ settleMs: 300, self: () => self });
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    npc.walkEnded();
    expect(sent).toHaveLength(1);
    advance(300);
    npc.tick();
    expect(sent).toHaveLength(2);
  });

  it("这个 NPC 开过菜单、知道服务距离：停在服务距离减余量处；不知道时停在 stopShortMm", () => {
    const self: PositionMm = { xMm: 0, yMm: 25000 };
    const { npc, walks } = setup({ self: () => self, stopShortMm: 1500, marginMm: 500 });
    npc.click(NPC);
    npc.receive(errorMessage("req-1", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    expect(walks[0]).toEqual({ xMm: NPC_AT.xMm - 1500, yMm: 25000 });
    npc.walkEnded();
    npc.receive(menuWith("req-2", 3000));
    npc.dismiss();
    npc.click(NPC);
    npc.receive(errorMessage("req-3", ErrorCode.WORLD_NPC_OUT_OF_RANGE));
    expect(walks[1]).toEqual({ xMm: NPC_AT.xMm - 2500, yMm: 25000 });
  });
});
