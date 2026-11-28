import { describe, expect, it } from "vitest";
import { runPool } from "./images.ts";

describe("runPool", () => {
  it("runs every task, never more than the limit at once", async () => {
    let running = 0;
    let peak = 0;
    const done: number[] = [];
    await runPool([1, 2, 3, 4, 5, 6], 2, async (item) => {
      running += 1;
      peak = Math.max(peak, running);
      await new Promise((resolve) => setTimeout(resolve, 5));
      running -= 1;
      done.push(item);
    });
    expect(done.sort()).toEqual([1, 2, 3, 4, 5, 6]);
    expect(peak).toBe(2);
  });

  it("stops starting new tasks after one fails, and reports that failure", async () => {
    const started: number[] = [];
    const run = runPool([1, 2, 3, 4, 5, 6, 7, 8], 2, async (item) => {
      started.push(item);
      await new Promise((resolve) => setTimeout(resolve, 5));
      if (item === 2) throw new Error("boom");
    });
    await expect(run).rejects.toThrow("boom");
    expect(started.length).toBeLessThan(8);
  });

  it("lets tasks already running finish before it reports a failure", async () => {
    let finished = 0;
    const run = runPool([1, 2], 2, async (item) => {
      if (item === 1) throw new Error("boom");
      await new Promise((resolve) => setTimeout(resolve, 20));
      finished += 1;
    });
    await expect(run).rejects.toThrow("boom");
    // Nothing is still writing once the failure is reported.
    expect(finished).toBe(1);
  });

  it("reports every task that failed, not just the first", async () => {
    const run = runPool([1, 2, 3], 3, async (item) => {
      await new Promise((resolve) => setTimeout(resolve, item));
      if (item !== 2) throw new Error(`boom ${item}`);
    });
    await expect(run).rejects.toThrow(/boom 1[\s\S]*boom 3/);
  });

  it("does nothing for an empty list", async () => {
    await expect(runPool([], 4, async () => undefined)).resolves.toBeUndefined();
  });
});
