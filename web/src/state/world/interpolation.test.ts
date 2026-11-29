import { describe, expect, it } from "vitest";
import { MoveState } from "../../gen/shj/v1/world_pb";
import { createInterpolationBuffers, type PoseSample } from "./interpolation";

const sample = (tick: number, xMm: number, facingMdeg = 0, moveState = MoveState.WALKING, speedMmS = 0): PoseSample => ({
  tick,
  position: { xMm, yMm: 0 },
  facingMdeg,
  moveState,
  speedMmS,
});

const make = (maxSamples = 8) => createInterpolationBuffers(() => 20, maxSamples, 250);

describe("插值缓冲", () => {
  it("两帧之间线性插值，结果取整毫米", () => {
    const b = make();
    b.push(1n, sample(10, 0));
    b.push(1n, sample(11, 1001));
    expect(b.sample(1n, 10.5)?.position.xMm).toBe(501);
  });

  it("早于最早一帧时停在最早一帧", () => {
    const b = make();
    b.push(1n, sample(10, 300));
    b.push(1n, sample(11, 400));
    expect(b.sample(1n, 5)?.position.xMm).toBe(300);
  });

  it("朝向按最短弧插值并落在 [0, 360000)", () => {
    const b = make();
    b.push(1n, sample(10, 0, 350000));
    b.push(1n, sample(11, 0, 10000));
    expect(b.sample(1n, 10.5)?.facingMdeg).toBe(0);
  });

  it("静止实体不外推；行走实体外推到上限为止", () => {
    const b = make();
    b.push(1n, sample(10, 0, 0, MoveState.IDLE, 0));
    expect(b.sample(1n, 20)).toMatchObject({ position: { xMm: 0 }, extrapolated: false });
    b.push(2n, sample(10, 0, 0, MoveState.WALKING, 4000));
    expect(b.sample(2n, 11)?.position.xMm).toBe(200); // 50ms
    expect(b.sample(2n, 100)?.position.xMm).toBe(1000); // 封顶 250ms
    expect(b.sample(2n, 11)?.extrapolated).toBe(true);
  });

  it("按朝向外推（90000 指向 +y）", () => {
    const b = make();
    b.push(1n, sample(10, 0, 90000, MoveState.WALKING, 4000));
    const p = b.sample(1n, 11)?.position;
    expect(p?.xMm).toBe(0);
    expect(p?.yMm).toBe(200);
  });

  it("每个实体只保留最近 N 帧；乱序旧帧被丢弃", () => {
    const b = make(2);
    b.push(1n, sample(10, 0));
    b.push(1n, sample(11, 100));
    b.push(1n, sample(12, 200));
    b.push(1n, sample(9, 99999));
    expect(b.sample(1n, 10)?.position.xMm).toBe(100); // 10 号帧已被挤出，停在最早保留的 11
    expect(b.sample(1n, 12)?.position.xMm).toBe(200);
  });

  it("drop 与 clear", () => {
    const b = make();
    b.push(1n, sample(10, 0));
    b.push(2n, sample(10, 0));
    b.drop(1n);
    expect(b.sample(1n, 10)).toBeNull();
    b.clear();
    expect(b.sample(2n, 10)).toBeNull();
  });
});
