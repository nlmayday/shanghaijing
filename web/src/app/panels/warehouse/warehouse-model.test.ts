import { describe, expect, it } from "vitest";
import { storeBlock, WAREHOUSE_SCREEN, type WarehouseItem } from "./warehouse-model";

const item = (over: Partial<WarehouseItem> = {}): WarehouseItem => ({
  instanceId: "1",
  name: "青锋剑",
  quality: "bao",
  category: "equipment",
  count: 1,
  bound: true,
  locked: false,
  ...over,
});

describe("仓库视图模型（02_requirements/15 §7）", () => {
  it("两种仓库各对应自己的 Screen ID", () => {
    expect(WAREHOUSE_SCREEN.character).toBe("UI-WH-001");
    expect(WAREHOUSE_SCREEN.account).toBe("UI-WH-002");
  });

  it("角色绑定物只能进原角色仓库：账号仓库挡下并给原因，角色仓库不挡", () => {
    expect(storeBlock("account", item({ characterBound: true }))).toBe("character_bound");
    expect(storeBlock("character", item({ characterBound: true }))).toBeNull();
  });

  it("账号绑定与非绑定物品可以进账号仓库", () => {
    expect(storeBlock("account", item({ characterBound: false }))).toBeNull();
    expect(storeBlock("account", item({ bound: false }))).toBeNull();
  });
});
