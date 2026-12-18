import { describe, expect, it } from "vitest";
import { CorrectionReason } from "../../gen/shj/v1/world_pb";
import { parseBakedMap } from "./bake-map";
import config from "./predict-config.json";
import { createPredictor } from "./predictor";
import { readSampleJson } from "./testing";
import type { OutgoingMove, PredictConfig, PredictNotice } from "./types";

const map = parseBakedMap(readSampleJson("expected.bake.json"));
const cfg: PredictConfig = config;
const SPEED = 4500;
const STEP_MS = 50;

/** 握手下发的纠偏阈值（DEC-2026-120②），测试里取正式配置的 1 米。 */
const HANDSHAKE_THRESHOLD_MM = 1000;

function setup(start = { xMm: 4000, yMm: 7000 }, threshold: () => number | null = () => HANDSHAKE_THRESHOLD_MM) {
  const sent: OutgoingMove[] = [];
  const notices: PredictNotice[] = [];
  const p = createPredictor({
    map,
    config: cfg,
    correctionThresholdMm: threshold,
    send: (m) => sent.push(m),
    notify: (n) => notices.push(n),
  });
  p.reset(start, 0);
  p.setSpeed(SPEED);
  let now = 0;
  const run = (ms: number): void => {
    for (let t = 0; t < ms; t += STEP_MS) {
      now += STEP_MS;
      p.tick(STEP_MS, now);
    }
  };
  return { p, sent, notices, run, now: () => now };
}

const correction = (xMm: number, yMm: number, reason: CorrectionReason, lastAcceptedSeq = 0, tick = 10) => ({
  position: { xMm, yMm },
  facingMdeg: 0,
  reason,
  lastAcceptedSeq,
  tick,
});

describe("按权威移速预测", () => {
  it("朝东走 1 秒，位移等于移速", () => {
    const { p, run, now } = setup({ xMm: 1000, yMm: 7000 });
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(1000);
    const v = p.view(now());
    expect(Math.abs(v.position.xMm - (1000 + SPEED))).toBeLessThanOrEqual(2);
    expect(v.position.yMm).toBe(7000);
  });

  it("发出带序号和上报位置的方向意图；方向不变时按 reportIntervalMs 重发，不按 tick 频率（P1-C14 第 6 步回拉）", () => {
    const { p, sent, run } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    expect(sent, "按键事件上不直接发，下一帧 tick 里发").toEqual([]);
    run(1000);
    expect(sent[0]).toMatchObject({ kind: "direction", seq: 1, angleMdeg: 0, reported: { xMm: 4000, yMm: 7000 } });
    expect(cfg.reportIntervalMs).toBeGreaterThanOrEqual(200);
    // 第一帧发出，此后每 reportIntervalMs 一条。
    expect(sent.length).toBe(1 + Math.floor((1000 - STEP_MS) / cfg.reportIntervalMs));
    expect(sent.map((m) => m.seq)).toEqual(sent.map((_, i) => i + 1));
  });

  it("停止指令发 stop 并不再移动", () => {
    const { p, sent, run, now } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(500);
    p.apply({ kind: "stop" }, now());
    const at = p.view(now()).position;
    run(500);
    expect(p.view(now()).position).toEqual(at);
    expect(sent[sent.length - 1]).toMatchObject({ kind: "stop" });
  });

  // 2026-12-08 DRIFT 排查（后端结论之外的客户端一点）：松键又在发送间隔内按回同一方向时，停步会被合并掉、服务端不知道，
  // 服务端一直在走；客户端那几毫秒若本地停了，就每次落后一点。停步还没发出时本地照常按原方向走，与服务端一致。
  it("停步还没发出就又按回同一方向：不发停步，本地位置与一直在走完全一样", () => {
    const tickTo = (q: ReturnType<typeof setup>["p"], from: number, to: number): void => {
      for (let t = from + 10; t <= to; t += 10) q.tick(10, t);
    };
    const a = setup({ xMm: 1000, yMm: 7000 });
    a.p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    tickTo(a.p, 0, 20);
    a.p.apply({ kind: "stop" }, 20);
    tickTo(a.p, 20, 30); // 上一条在 t=10 发出，t=30 还不到 minTurnGapMs，停步没发
    a.p.apply({ kind: "direction", dx: 1, dy: 0 }, 30);
    tickTo(a.p, 30, 1000);
    const b = setup({ xMm: 1000, yMm: 7000 });
    b.p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    tickTo(b.p, 0, 1000);
    expect(a.sent.filter((m) => m.kind === "stop")).toEqual([]);
    expect(a.p.view(1000).position).toEqual(b.p.view(1000).position);
  });

  it("停步真的发出后才停：发出之前按原方向走，发出之后不再移动", () => {
    const { p, sent } = setup({ xMm: 1000, yMm: 7000 });
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    for (let t = 10; t <= 20; t += 10) p.tick(10, t);
    p.apply({ kind: "stop" }, 20);
    let stoppedAt: number | null = null;
    for (let t = 30; t <= 300; t += 10) {
      const before = sent.length;
      p.tick(10, t);
      if (stoppedAt === null && sent.slice(before).some((m) => m.kind === "stop")) stoppedAt = p.view(t).position.xMm;
    }
    expect(stoppedAt).not.toBeNull();
    expect(p.view(300).position.xMm).toBe(stoppedAt);
    // 停步最早在上一条发出后 minTurnGapMs 才能发，这段时间里照原方向走了。
    expect(stoppedAt as number).toBeGreaterThan(1000 + (SPEED * 20) / 1000);
  });

  it("速度为 0（还没有属性）时不预测", () => {
    const { p, run, now } = setup();
    p.setSpeed(0);
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(500);
    expect(p.view(now()).position).toEqual({ xMm: 4000, yMm: 7000 });
  });
});

describe("与服务端相同的阻挡", () => {
  it("朝墙走，本地停在墙前，不进入也不压边", () => {
    const { p, run, now } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(3000);
    const x = p.view(now()).position.xMm;
    expect(x).toBeLessThan(8000);
    expect(x).toBeGreaterThan(7900);
  });

  it("点地路径被挡时停下并通知", () => {
    const { p, run, notices } = setup();
    p.apply({ kind: "path", waypoints: [{ xMm: 16000, yMm: 7000 }] }, 0);
    run(3000);
    expect(notices).toEqual(["blocked"]);
  });

  it("点地路径走完发 stop 并通知到达", () => {
    const { p, sent, run, notices, now } = setup();
    p.apply({ kind: "path", waypoints: [{ xMm: 6000, yMm: 7000 }] }, 0);
    run(1000);
    expect(sent[0]).toMatchObject({ kind: "path", seq: 1 });
    expect(notices).toEqual(["arrived"]);
    expect(sent[sent.length - 1]).toMatchObject({ kind: "stop" });
    expect(Math.abs(p.view(now()).position.xMm - 6000)).toBeLessThanOrEqual(cfg.arriveRadiusMm);
  });
});

describe("方向行走与服务端逐位一致（world/move 的腿与 rules/geom.Slide）", () => {
  it("斜向（3,1）走 1 秒：每帧 225000 微米，位置与服务端同法取整，精确到毫米", () => {
    // 服务端：角度 18435 千分度，腿上 4500000 微米 = (4269074, 1423029) 微米（Go 代码算出）。
    const { p, run, now } = setup({ xMm: 1000, yMm: 1000 });
    p.apply({ kind: "direction", dx: 3, dy: 1 }, 0);
    run(1000);
    expect(p.view(now()).position).toEqual({ xMm: 5269, yMm: 2423 });
  });

  it("正撞墙：停在保护带外（接触时间向下取整，7998.499 毫米，显示 7998）", () => {
    const { p, run, now } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(3000);
    expect(p.view(now()).position).toEqual({ xMm: 7998, yMm: 7000 });
  });

  it("朝西撞 45° 斜墙（blk_rock 斜边 x+y=30000）：沿墙投影往西北滑，不再按轴停住", () => {
    // 旧规则（按轴滑）：只剩 y 分量为 0，原地不动。新规则：余下位移投影到墙上，沿墙向西北走。
    const { p, run, now } = setup({ xMm: 19000, yMm: 13000 });
    p.apply({ kind: "direction", dx: -1, dy: 0 }, 0);
    run(1000);
    const v = p.view(now()).position;
    // 约 0.44 秒走到墙（x≈17002），余下 0.56 秒沿墙每轴 2250 毫米/秒：约 (15750, 14250)。
    expect(v.yMm).toBeGreaterThan(14000);
    expect(v.xMm).toBeLessThan(16000);
    expect(v.xMm + v.yMm).toBeGreaterThanOrEqual(30001);
  });
});

describe("前摇与动作锁定", () => {
  it("锁定期间不预测移动也不发意图，解锁后继续", () => {
    const { p, sent, run, now } = setup();
    p.setLocked(true, 0);
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(500);
    expect(p.view(now()).position).toEqual({ xMm: 4000, yMm: 7000 });
    expect(sent).toEqual([]);
    p.setLocked(false, now());
    expect(sent).toHaveLength(1);
    run(500);
    expect(p.view(now()).position.xMm).toBeGreaterThan(5000);
  });
});

describe("对账", () => {
  it("确认后丢弃已确认的输入", () => {
    const { p, run, now } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(500);
    const before = p.pendingCount();
    expect(before).toBeGreaterThan(2);
    p.onCorrection(correction(5000, 7000, CorrectionReason.DRIFT, 2), now());
    expect(p.pendingCount()).toBe(before - 2);
    expect(p.corrections()[0]).toMatchObject({ dropped: 2 });
  });

  it("偏差在阈值内：位置立即对齐权威，画面平滑收敛", () => {
    const { p, run, now } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(500);
    const shown = p.view(now()).position;
    const auth = { xMm: shown.xMm - 400, yMm: shown.yMm };
    p.onCorrection(correction(auth.xMm, auth.yMm, CorrectionReason.DRIFT), now());
    expect(p.view(now()).position.xMm).toBe(shown.xMm); // 刚收到时画面不跳
    const mid = p.view(now() + cfg.smoothMs / 2).position.xMm;
    expect(mid).toBeLessThan(shown.xMm);
    expect(mid).toBeGreaterThan(auth.xMm);
    expect(p.view(now() + cfg.smoothMs).position.xMm).toBe(auth.xMm);
    expect(p.corrections()[0]).toMatchObject({ action: "smooth", reason: CorrectionReason.DRIFT });
  });

  it("偏差超过阈值：直接回到权威位置", () => {
    const { p, run, now } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(500);
    const shown = p.view(now()).position;
    p.onCorrection(correction(shown.xMm - 3000, shown.yMm, CorrectionReason.DRIFT), now());
    expect(p.view(now()).position).toEqual({ xMm: shown.xMm - 3000, yMm: shown.yMm });
    expect(p.corrections()[0]).toMatchObject({ action: "snap" });
  });

  it("阈值取自握手下发值：同样 400 毫米的偏差，阈值 300 时直接回拉，阈值 1000 时平滑", () => {
    let threshold = 300;
    const { p, run, now } = setup(undefined, () => threshold);
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(500);
    let shown = p.view(now()).position;
    p.onCorrection(correction(shown.xMm - 400, shown.yMm, CorrectionReason.DRIFT), now());
    expect(p.corrections().at(-1)).toMatchObject({ action: "snap" });
    threshold = 1000; // 重连后握手下发了新值
    run(500);
    shown = p.view(now()).position;
    p.onCorrection(correction(shown.xMm - 400, shown.yMm, CorrectionReason.DRIFT), now());
    expect(p.corrections().at(-1)).toMatchObject({ action: "smooth" });
  });

  it("还没有握手值（模拟数据源）：不猜阈值，直接回到权威位置", () => {
    const { p, run, now } = setup(undefined, () => null);
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(500);
    const shown = p.view(now()).position;
    p.onCorrection(correction(shown.xMm - 10, shown.yMm, CorrectionReason.DRIFT), now());
    expect(p.corrections().at(-1)).toMatchObject({ action: "snap" });
  });

  it("带原因的纠正（被挡）：直接回到权威位置并取消点地路径", () => {
    const { p, run, now } = setup();
    p.apply({ kind: "path", waypoints: [{ xMm: 6000, yMm: 7000 }] }, 0);
    run(100);
    const shown = p.view(now()).position;
    p.onCorrection(correction(shown.xMm - 100, 7000, CorrectionReason.BLOCKED), now());
    expect(p.view(now()).position).toEqual({ xMm: shown.xMm - 100, yMm: 7000 });
    run(1000);
    expect(p.view(now()).position).toEqual({ xMm: shown.xMm - 100, yMm: 7000 });
  });

  it("TELEPORT 纠正时按着方向键：下一条移动上报马上从落点发出（服务端放置封口要求离落点 1 米内，a/placement-guard）", () => {
    const sent: OutgoingMove[] = [];
    const p = createPredictor({ map, config: cfg, correctionThresholdMm: () => HANDSHAKE_THRESHOLD_MM, send: (m) => sent.push(m) });
    p.reset({ xMm: 4000, yMm: 7000 }, 0);
    p.setSpeed(8000);
    let t = 0;
    p.apply({ kind: "direction", dx: 1, dy: 0 }, t);
    for (let i = 0; i < 6; i += 1) p.tick(50, (t += 50));
    // 刚重发过一条方向上报就被传送：不能等到下一次定期重发（200 毫秒后已走出 1.6 米）。
    const lastBefore = sent.length;
    p.onCorrection(correction(2000, 3000, CorrectionReason.TELEPORT, 99, 20), t + 1);
    for (let i = 0; i < 4; i += 1) p.tick(50, (t += 50));
    const first = sent[lastBefore];
    expect(first, "传送后没有发出移动上报").toBeDefined();
    expect(Math.hypot((first?.reported.xMm ?? 0) - 2000, (first?.reported.yMm ?? 0) - 3000)).toBeLessThanOrEqual(1000);
  });

  it("纠正后方向移动从权威位置继续", () => {
    const { p, run, now } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    run(300);
    p.onCorrection(correction(4000, 7000, CorrectionReason.TELEPORT), now());
    run(500);
    const x = p.view(now() + cfg.smoothMs).position.xMm;
    expect(Math.abs(x - (4000 + SPEED / 2))).toBeLessThanOrEqual(2);
  });

  it("模拟 80 毫秒延迟走 1 分钟：每次对账都只是平滑，没有硬回拉", () => {
    const { p, run, now } = setup({ xMm: 2000, yMm: 2000 });
    const lagMm = Math.round((SPEED * 80) / 1000);
    let dir = 1;
    p.apply({ kind: "direction", dx: dir, dy: 0 }, 0);
    for (let i = 0; i < 60; i += 1) {
      run(1000);
      const here = p.view(now()).position;
      if (i % 5 === 4) {
        p.onCorrection(correction(here.xMm - dir * lagMm, here.yMm, CorrectionReason.DRIFT, 0, i), now());
      }
      const x = p.view(now()).position.xMm;
      if (x > 6000 || x < 1500) {
        dir = -dir;
        p.apply({ kind: "direction", dx: dir, dy: 0 }, now());
      }
    }
    expect(p.corrections()).toHaveLength(12);
    expect(p.corrections().every((c) => c.action === "smooth" && c.errorMm <= lagMm + 5)).toBe(true);
  });

  it("纠正记录保留原因码，数量有上限", () => {
    const { p, now } = setup();
    for (let i = 0; i < cfg.debugLogSize + 5; i += 1) {
      p.onCorrection(correction(4000, 7000, CorrectionReason.LAG, 0, i), now());
    }
    const log = p.corrections();
    expect(log).toHaveLength(cfg.debugLogSize);
    expect(log[log.length - 1]).toMatchObject({ reason: CorrectionReason.LAG, tick: cfg.debugLogSize + 4 });
  });
});

describe("路径分段提交（DEC-2026-129 补充）", () => {
  const route = [5000, 5500, 6000, 6500, 7000].map((xMm) => ({ xMm, yMm: 7000 }));

  function segmented(maxPoints: number) {
    const sent: OutgoingMove[] = [];
    const p = createPredictor({ map, config: cfg, correctionThresholdMm: () => HANDSHAKE_THRESHOLD_MM, pathMaxPoints: () => maxPoints, send: (m) => sent.push(m) });
    p.reset({ xMm: 4000, yMm: 7000 }, 0);
    p.setSpeed(SPEED);
    let now = 0;
    const run = (ms: number): void => {
      for (let t = 0; t < ms; t += STEP_MS) {
        now += STEP_MS;
        p.tick(STEP_MS, now);
      }
    };
    return { p, sent, run, now: () => now };
  }

  /** 新提交的段（终点变了）；移动中定期重发同一段（终点不变）不算新段（2026-12-15 点地重发）。 */
  const segments = (sent: readonly OutgoingMove[]): Extract<OutgoingMove, { kind: "path" }>[] => {
    const out: Extract<OutgoingMove, { kind: "path" }>[] = [];
    for (const m of sent) {
      if (m.kind !== "path") continue;
      const prev = out[out.length - 1];
      const end = (x: typeof m): string => JSON.stringify(x.waypoints[x.waypoints.length - 1]);
      if (prev === undefined || end(prev) !== end(m)) out.push(m);
    }
    return out;
  };
  const pathLens = (sent: readonly OutgoingMove[]): number[] => segments(sent).map((m) => m.waypoints.length);

  it("超过上限时先发前 N 点，每段不超过 N", () => {
    const { p, sent, run } = segmented(2);
    p.apply({ kind: "path", waypoints: route }, 0);
    run(STEP_MS);
    expect(pathLens(sent)).toEqual([2]);
  });

  it("走完一段后接着发下一段，中间不发 stop，最后发 stop", () => {
    const { p, sent, run, now } = segmented(2);
    p.apply({ kind: "path", waypoints: route }, 0);
    run(3000);
    expect(pathLens(sent)).toEqual([2, 2, 1]);
    expect(sent.slice(0, -1).some((m) => m.kind === "stop")).toBe(false);
    expect(sent[sent.length - 1]).toMatchObject({ kind: "stop" });
    expect(Math.abs(p.view(now()).position.xMm - 7000)).toBeLessThanOrEqual(cfg.arriveRadiusMm);
  });

  it("衔接段的第一个点是上一段的下一个路点，不回拉", () => {
    const { p, sent, run } = segmented(2);
    p.apply({ kind: "path", waypoints: route }, 0);
    run(3000);
    const second = segments(sent)[1];
    expect(second?.kind === "path" && second.waypoints[0]).toEqual({ xMm: 6000, yMm: 7000 });
  });

  it("上限为 0 视为不限，一次发完", () => {
    const { p, sent, run } = segmented(0);
    p.apply({ kind: "path", waypoints: route }, 0);
    run(STEP_MS);
    expect(pathLens(sent)).toEqual([5]);
  });
});
