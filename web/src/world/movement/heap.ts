/** 按优先级取最小值的二叉堆（A* 的开放表）。 */
export class MinHeap {
  private readonly items: number[] = [];
  private readonly prio: number[] = [];

  get size(): number {
    return this.items.length;
  }

  push(item: number, priority: number): void {
    this.items.push(item);
    this.prio.push(priority);
    let i = this.items.length - 1;
    while (i > 0) {
      const p = (i - 1) >> 1;
      if ((this.prio[p] ?? 0) <= priority) break;
      this.swap(i, p);
      i = p;
    }
  }

  pop(): number | undefined {
    const n = this.items.length;
    if (n === 0) return undefined;
    const top = this.items[0];
    this.swap(0, n - 1);
    this.items.pop();
    this.prio.pop();
    let i = 0;
    for (;;) {
      const l = 2 * i + 1;
      const r = l + 1;
      let m = i;
      if (l < this.items.length && (this.prio[l] ?? 0) < (this.prio[m] ?? 0)) m = l;
      if (r < this.items.length && (this.prio[r] ?? 0) < (this.prio[m] ?? 0)) m = r;
      if (m === i) break;
      this.swap(i, m);
      i = m;
    }
    return top;
  }

  private swap(a: number, b: number): void {
    const ia = this.items[a] ?? 0;
    const pa = this.prio[a] ?? 0;
    this.items[a] = this.items[b] ?? 0;
    this.prio[a] = this.prio[b] ?? 0;
    this.items[b] = ia;
    this.prio[b] = pa;
  }
}
