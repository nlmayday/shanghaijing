// 境界阶梯（窗口通用规格，境界页的视觉主体）：大境界的顺序与每个大境界含哪些节点，必须与配置表一致，不在代码里另写一份。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasCopy } from "../../../i18n";
import { REALM_LADDER, ladderOf } from "./realm-ladder";

const read = (file: string): string => readFileSync(fileURLToPath(new URL(`../../../../../data/config/realm/${file}`, import.meta.url)), "utf8");
const realms = [...read("realms.yaml").matchAll(/display_name_key:\s*(\S+?),\s*realm_id:\s*(\S+?),\s*realm_order:\s*(\d+)/gu)]
  .map((m) => ({ nameKey: m[1] as string, id: m[2] as string, order: Number(m[3]) }))
  .sort((a, b) => a.order - b.order);
const nodes = [...read("realm_nodes.yaml").matchAll(/node_id:\s*(\d+)\s+realm_id:\s*(\S+)/gu)].map((m) => ({ node: Number(m[1]), realmId: m[2] as string }));

describe("境界阶梯与配置一致", () => {
  it("大境界顺序、名字键与 realms.yaml 一致", () => {
    expect(realms.length).toBeGreaterThan(0);
    expect(REALM_LADDER.map((r) => ({ id: r.id, nameKey: r.nameKey }))).toEqual(realms.map((r) => ({ id: r.id, nameKey: r.nameKey })));
  });

  it("每个大境界含的节点与 realm_nodes.yaml 一致", () => {
    expect(nodes.length).toBeGreaterThan(0);
    for (const r of REALM_LADDER) expect(r.nodes, r.id).toEqual(nodes.filter((n) => n.realmId === r.id).map((n) => n.node));
  });

  it("每个大境界名都有文案", () => {
    expect(REALM_LADDER.filter((r) => !hasCopy(r.nameKey)).map((r) => r.nameKey)).toEqual([]);
  });
});

describe("按当前节点给出每一阶的状态", () => {
  it("当前大境界 current，之前 done，之后 future；当前阶里标出第几小阶", () => {
    const steps = ladderOf(3);
    expect(steps.map((s) => s.state)).toEqual(["current", "future", "future", "future", "future"]);
    expect(steps[0]?.stages).toEqual(["done", "done", "current", "future"]);
    expect(steps[1]?.stages).toEqual(["future", "future", "future", "future"]);
  });

  it("跨到下一个大境界", () => {
    const steps = ladderOf(6);
    expect(steps.map((s) => s.state)).toEqual(["done", "current", "future", "future", "future"]);
    expect(steps[0]?.stages).toEqual(["done", "done", "done", "done"]);
    expect(steps[1]?.stages).toEqual(["done", "current", "future", "future"]);
  });

  it("节点 0（快照未到）全部 future，不报错", () => {
    expect(ladderOf(0).every((s) => s.state === "future")).toBe(true);
  });
});
