// 测试用假时钟：手动推进，按到期时间顺序触发定时器。不进正式构建。
import type { Clock, TimerId } from "../connection";

interface Timer {
  readonly id: number;
  readonly at: number;
  readonly fn: () => void;
}

export interface FakeClock extends Clock {
  advance(ms: number): void;
  pending(): number;
}

export function createFakeClock(start = 0): FakeClock {
  let now = start;
  let nextId = 1;
  let timers: Timer[] = [];
  return {
    now: () => now,
    setTimeout(fn, ms) {
      const id = nextId++;
      timers = [...timers, { id, at: now + Math.max(0, ms), fn }];
      return id as TimerId;
    },
    clearTimeout(id) {
      timers = timers.filter((t) => t.id !== (id as number));
    },
    advance(ms) {
      const target = now + ms;
      for (;;) {
        const due = timers.filter((t) => t.at <= target).sort((a, b) => a.at - b.at || a.id - b.id)[0];
        if (!due) break;
        timers = timers.filter((t) => t.id !== due.id);
        now = due.at;
        due.fn();
      }
      now = target;
    },
    pending: () => timers.length,
  };
}
